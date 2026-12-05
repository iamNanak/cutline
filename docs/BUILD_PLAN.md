# Build plan

Phases in order. Each has a "done when" that is checked by running it, not by reading code.

## Phase 0: Foundations ✅ (2026-12-06)

- [x] Repo, Makefile gates (`check-fast`, `check`), golangci-lint + lefthook pinned in `tools.mod`, CI (Linux + macOS full gate, Windows build)
- [x] `CONSTRAINTS.md`, `CLAUDE.md`, `docs/SYSTEM_DESIGN.md`, ADRs 0001–0004, market audit
- [x] `pkg/config`: typed env loader, collects errors, never prints values, `Secret`
- [x] `pkg/procx`: subprocess runner (timeout, cancel kills the group, capped output, typed errors)
- [x] `pkg/storage`: SQLite + per-module migrations
- [x] `pkg/outbox` + `pkg/bus`: transactional outbox, ordered relay with retry and parking, idempotent consumers
- [x] `pkg/ops`: operation registry → MCP server, CLI, HTTP API; JSON Schema contracts (`contracts/ops.json`)
- [x] `modules/system`: the `doctor` operation (ffmpeg, ffprobe, data folder, whisper-cli, whisper model) with per-OS fixes
- [x] Boundary rules R1–R6 (`tools/archcheck`) with a test that breaks each rule on purpose; `scripts/modcheck.sh`
- **Done when** ✅: `doctor` gives the same report from CLI, MCP (real stdio session) and HTTP from one definition; the boundary check fails on a deliberate cross-module import.

## Phase 1: Clean-cut core (≈ 3 weeks)

- [ ] `project` module: create/open a project folder; recent projects
- [ ] `media` module: import, probe (ffprobe), media ids, proxies, thumbnails, waveform
- [ ] `jobs` module: queue, progress events, cancel, concurrency limit; `job_status` op
- [ ] `transcribe` module: whisper-cli → word-level transcript, cached by content hash
- [ ] `analysis` module: silences, loudness, filler words, retakes
- [ ] `timeline` module: document, verbs (add_media, trim, split, remove_silence, cut_words, remove_retakes, caption_speech, reframe, set_loudness, make_short), op log, undo/redo
- [ ] `render` module: single-track compile → ffmpeg → MP4; receipts
- [ ] `export` module: MP4 presets, SRT
- [ ] `review_look`: stills + contact sheet
- [ ] Close the CONSTRAINTS gaps: coverage gate in CI, licence check, automated `serve` test
- **Done when:** in Claude Code, "cut the pauses and retakes in take1.mov, caption it, 9:16" produces an MP4; every step undoes; golden tests pin the ffmpeg arguments.

## Phase 2: Graphics engine and layered compositing (≈ 3 weeks)

- [ ] `templates/` (TypeScript, HyperFrames seek protocol), `graphics` module (renderer sidecar → alpha layers)
- [ ] Layered compiler; animated caption styles; first 2 styles
- **Done when:** a style renders identical graphics layers twice; UI preview matches export within tolerance.

## Phase 3: Premium look (≈ 4 weeks)

- [ ] `cutline-vision` sidecar (MediaPipe + MODNet via ONNX); "word behind the speaker"
- [ ] Face-tracking reframe + punch-ins; `audio` module (SFX on cues, music lowered under speech, voice clean-up)
- [ ] 4–5 styles; taste review v1 (hook, caption over face, beat sync, safe zones)
- **Done when:** a raw talking-head clip becomes a short with text behind the speaker, SFX, music and camera moves in under ~2× the clip length on an M-series Mac, with a review score.

## Phase 4: Editor UI and built-in chat (≈ 3–4 weeks)

- [ ] `web/` React editor: media, preview (same templates), multitrack timeline, transcript editing, style + review panels, live agent edits
- [ ] `agent` module: chat with the user's own key, same operations
- **Done when:** a person takes over an agent edit, changes a caption and a zoom, re-renders; the chat does the Phase 1 flow without Claude Code.

## Phase 5: Premium layer (≈ 4 weeks)

- [ ] Style Profile + cloning from user-supplied reference videos, similarity score
- [ ] Best-moment finder (batch shorts), b-roll auto-match, brand kits, platform presets, FCPXML/Premiere export, hook builder
- **Done when:** from 3 reference reels the system writes an editable Style Profile and a new edit scores above the similarity threshold.

## Phase 6: Distribution and open core (≈ 2–3 weeks)

- [ ] Signed/notarised installers; MCP-host auto-registration with config backups; install page written for agents
- [ ] Device-flow licensing, signed Pro packs, self-update, opt-in telemetry, docs site
- **Done when:** a fresh Mac goes from one pasted line to a first Pro render, with every changed config file backed up.

## Phase 7: Cloud later

- [ ] Cloud render service (`render` + `vision` split out behind the same interfaces), team review links, publishing, results feedback
