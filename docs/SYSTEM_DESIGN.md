# System design

How Cutline is built and why. Decisions with their trade-offs live in `docs/adr/`.

## 1. The product in one picture

```
  Claude Code / Desktop / Codex        Built-in chat (user's key)     You, in the editor UI
            │ MCP (stdio)                       │                            │ HTTP + live updates
            ▼                                   ▼                            ▼
  ┌────────────────────────────── cutline (one Go binary) ───────────────────────────────┐
  │  Transports:  mcp  ·  cli  ·  http  ·  agent (built-in chat)                         │
  │        └──────────────── all generated from ONE operation registry ─────┘            │
  │                                       │                                              │
  │  Core modules:  project · media · timeline · styles · review · export · assets       │
  │  Work modules:  jobs → transcribe · analysis · vision · graphics · audio · render    │
  │  Platform (pkg/): config · storage(SQLite) · bus + outbox · procx · ops              │
  └──────────────────────────────────────────────────────────────────────────────────────┘
            │ subprocesses (kept out of the main binary)
            ▼
   ffmpeg · whisper-cli · cutline-vision (ONNX: matting, faces) · graphics renderer (headless Chrome)
```

The AI app is the brain: it reads a **text** transcript and a few stills, then decides. Cutline is the hands: deterministic edits on a timeline, rendered locally. The AI never watches the whole video, which keeps token use low.

## 2. Principles

1. **One operation list, many doors.** An operation is defined once (`pkg/ops`). MCP tools, CLI commands, HTTP routes and the built-in chat's tools are derived from it. The doors cannot drift apart, and adding a capability is one place.
2. **The timeline document is the single source of truth.** Every edit is an op in a log, so undo/redo, "who changed what" (agent or person) and reproducible renders come for free.
3. **Modular monolith.** One binary for simplicity and a local-first install; strict module boundaries so any module can become its own service or repo later (section 4).
4. **Pure domain, thin adapters.** Rules live in `internal/domain` and are tested without a computer. Adapters talk to processes, files and databases.
5. **Heavy and native work in subprocesses.** ffmpeg, whisper, ONNX and Chrome run through `pkg/procx`: timeouts, cancel, capped output, never a shell. The main binary stays pure Go (cross-compiles; a model crash never takes the editor down).
6. **Long work is a job.** Calls return a job id at once; progress streams to the UI; the agent polls or waits.
7. **Local first, cloud later.** Local storage is SQLite + a project folder. The same interfaces can later sit on Postgres, object storage and a remote queue.

## 3. Platform packages (`pkg/`)

| Package | Job |
|---|---|
| `config` | Typed settings from `CUTLINE_*` env; collects every error; never prints values; `Secret` type. The only reader of env. |
| `procx` | Run outside programs: arg list, timeout, cancel that kills the process group, capped output, typed errors (`ErrNotFound`, `ErrTimeout`, `*ExitError`). |
| `storage` | Open SQLite (WAL, busy timeout, one connection) and apply **per-module** migrations (`schema_migrations(module, version)`). |
| `outbox` | Save an event in the same transaction as the state change; `Relay` publishes in order, retries, parks poison events after N attempts. |
| `bus` | In-process publish/subscribe; `OnceTx` makes consumers idempotent (records the event id in the consumer's transaction). |
| `ops` | The operation registry: typed `In`/`Out` structs → JSON Schemas (field tag `jsonschema:"…"` = description the AI reads), strict validation, coded errors. |
| `ops/mcpserver` · `ops/cli` · `ops/httpapi` | The three transports generated from the registry. |

## 4. Module rules

A module is one feature area (e.g. `timeline`, `render`):

```
modules/<name>/
  <name>.go            wiring: Config, LoadConfig(l), Deps, New(cfg, deps), Operations()
  api/                 public types and interfaces other modules may use
  internal/
    domain/            pure rules (no exec / HTTP / SQL / storage / SDKs)
    transport/         operation definitions (ops.New) → domain + adapters
    <adapter>/         probe, store, ffmpeg, … (talk to the outside world)
  migrations/          NNNN_name.sql, tables prefixed "<name>_"
  README.md
```

Rules, enforced by `tools/archcheck` (`make boundaries`) and the Go compiler:

| Rule | Meaning |
|---|---|
| R1 | `pkg/` never imports `modules/` or `cmd/` |
| R2 | A module uses another module only via `modules/<other>/api` (Go already blocks `internal/`) |
| R3 | Only `cmd/` imports a module's wiring package |
| R4 | `internal/domain` stays pure |
| R5 | Only `pkg/config` reads environment variables |
| R6 | Only `modules/agent` imports LLM SDKs |

Also:
- **The caller owns the interface.** When `render` needs `vision`, `render` declares a small interface; `cmd` plugs in the in-process implementation. After a split, a network client implements the same interface, and domain code doesn't change.
- **Each module owns its tables** and migrates them itself; no module reads another's tables.
- **Each module has its own typed config**; every cross-module address is config, so moving a module is a config change.
- **Isolation proof:** `scripts/modcheck.sh` copies only `go.mod`, `pkg/`, every `*/api` and the module into an empty folder and builds it. This is the cut a future per-module Dockerfile or repo makes.

### Adding a module (checklist)

1. Create the folder layout above.
2. Wiring package: `LoadConfig` reads only this module's keys; `New` takes `Config` + `Deps` (interfaces the module needs).
3. Operations in `internal/transport` with `ops.New`.
4. In `cmd/cutline/app.go`: load its config in `loadConfig`, construct it in `registry`, register its ops.
5. `make contracts`, `make check`.

## 5. Contracts

- **Operations:** JSON Schema generated from Go types, published as `contracts/ops.json` (checked by `TestContractIsUpToDate`). The editor UI's TypeScript types will be generated from it. See ADR 0002.
- **Events:** topic + JSON payload; payload types live in the publishing module's `api` package.
- **Module-to-module RPC after a split:** chosen when the first split happens (ADR 0002 keeps protobuf/Connect as the default candidate).

## 6. Local data

- **Database:** `<data dir>/cutline.db` (SQLite, pure-Go driver, no cgo).
- **Project folder (Phase 1+):** `MyShort.cutline/{timeline.json, oplog.jsonl, media.json, cache/…, renders/, receipts/}`. It is portable and can be put in git.
- **Caches** are keyed by content hash + model version, so nothing is computed twice.

## 7. The timeline model (Phase 1–2)

Start from the proven shape (verb-based edits, op log, media ids derived from the path, several named timelines, a pure compiler tested on its ffmpeg arguments, FCPXML export) and add:

- **Real layers:** track kinds `video | graphics | caption | audio | matte`, and a role (`anchor` speech / `follower` music) for automatic ducking.
- **Sparse keyframes** per property, counted from the clip's own start, with named easing.
- **Camera curve:** focal point + zoom over time (reframe, punch-ins).
- **Geometry layer:** person mask + face track, so captions and graphics avoid the face and "behind the speaker" layers know where the person is.
- **Style cues** (emphasis words, beats, SFX cues) as first-class items, so a style is just a set of ops.

## 8. The render pipeline (Phase 2–3)

```
timeline.json ─► render.compile (pure) ─► RenderPlan (layers + time ranges)
   ├─ graphics: only the seconds with graphics → see-through layers (ProRes 4444 / WebM alpha)
   ├─ vision:   only frames that need "behind the speaker" → matte video
   ├─ audio:    voice + music lowered under speech + SFX → one track at −14 LUFS
   └─ ffmpeg:   footage (camera curve) → "behind" graphics → speaker cut out → front graphics + captions
      ─► final.mp4 + receipt.json (timeline version, asset versions, engine version)
```

- **Graphics:** HTML/CSS/JS templates in TypeScript using the HyperFrames seek protocol (Apache-2.0). Each frame time is frame ÷ fps; the page is seeked, never played live, so output is deterministic. The UI previews the same templates. See ADR 0003.
- **Matting:** MediaPipe selfie segmenter (fast, safe zones) + MODNet (soft edges) via ONNX Runtime in the `cutline-vision` sidecar; BiRefNet as a slow HQ mode.
- **Transcription:** whisper-cli subprocess.

## 9. Agent surface

About 10 MCP tools, few and broad, because tool choice degrades with long lists:
`project_open`, `media_add`, `transcript_get`, `timeline_show`, `timeline_edit` (verbs), `style_apply`, `timeline_undo`/`redo`, `render_start`/`job_status`, `review_look` (stills + scores), `export`, `doctor`.

Plus MCP prompts and Claude Code skills, one per style.

## 10. Security

- The HTTP API binds to loopback only, rejects non-loopback `Host` (DNS rebinding) and foreign `Origin`.
- No secret is ever printed (`config.Secret`); internal errors reach users as "internal error", while details go to logs.
- Subprocess args never pass through a shell.
- Pro packs (Phase 6) are signed bundles; licences use device-flow activation.
