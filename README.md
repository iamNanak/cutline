# Cutline

**Raw clip in, finished short out, on your own computer.**

Cutline is a local-first AI video editor for Reels, Shorts and TikTok. The AI app you already use (Claude Code, Claude Desktop, Codex) is the brain; Cutline is the hands: it cuts, captions, adds motion graphics, sound and camera moves, and renders the MP4 on your machine. No uploads, no credits.

> Status: **Phase 0 (foundations) done.** No video features yet. See [docs/BUILD_PLAN.md](docs/BUILD_PLAN.md).
> Working name; the open-source licence is not chosen yet.

## Try it

```bash
make build
./bin/cutline doctor      # checks ffmpeg, ffprobe, whisper-cli, the speech model, the data folder
./bin/cutline help
```

Use it from Claude Code (MCP over stdio):

```bash
claude mcp add cutline -s user -- "$PWD/bin/cutline" mcp
```

Run the local HTTP API (for the editor UI, later):

```bash
./bin/cutline serve       # http://127.0.0.1:7311  · GET /v1/ops · POST /v1/ops/doctor
```

## How it is built (one minute)

- **One list of operations, many doors.** Each operation is defined once in Go (`pkg/ops`). The MCP tools, CLI commands, HTTP endpoints and (later) the built-in chat are all generated from it. `contracts/ops.json` is the generated contract.
- **A modular monolith.** One binary, but each feature lives in its own module (`modules/<name>`) with its own config, tables and tests, and talks to other modules only through their `api` package. Lint rules enforce this (`make boundaries`), and `make modcheck` proves each module builds alone, so any module can later become its own service or repo.
- **Heavy work in separate programs.** ffmpeg, whisper.cpp, ONNX models and headless Chrome run as subprocesses (`pkg/procx`), so the main binary stays pure Go.

Details: [docs/SYSTEM_DESIGN.md](docs/SYSTEM_DESIGN.md).

## Layout

```
cmd/cutline/        the binary: wiring only (CLI, `mcp`, `serve`)
modules/<name>/     one feature area: <name>.go (wiring) · api/ (public) · internal/ (private)
pkg/                shared platform code only: config, storage, bus, outbox, procx, ops
contracts/          generated operation contract (ops.json)
tools/archcheck/    module boundary rules
docs/               design, plan, decisions (adr/), market audit
```

## Commands

| Command | What it does |
|---|---|
| `make build` | Build `bin/cutline` |
| `make check` | The full gate: tidy, vet, lint, tests (race), boundaries, modcheck |
| `make check-fast` | vet + boundaries |
| `make contracts` | Regenerate `contracts/ops.json` after changing an operation |
| `make hooks` | Install git hooks (lefthook) |
| `make doctor` | Build and run `cutline doctor` |

Dev tools (golangci-lint, lefthook) are pinned in `tools.mod` and run through `go tool`; nothing is installed globally.

## Settings

All settings are environment variables starting with `CUTLINE_`:

| Variable | Default | Used for |
|---|---|---|
| `CUTLINE_DATA_DIR` | `~/Library/Application Support/Cutline` (macOS) | database, caches |
| `CUTLINE_HTTP_ADDR` | `127.0.0.1:7311` | `serve` (loopback only) |
| `CUTLINE_LOG_LEVEL` | `info` | logs (always on stderr) |
| `CUTLINE_FFMPEG_PATH` / `CUTLINE_FFPROBE_PATH` | `ffmpeg` / `ffprobe` | video tools |
| `CUTLINE_WHISPER_PATH` | `whisper-cli` | transcription |
| `CUTLINE_WHISPER_MODEL` | (none) | the whisper model file |
