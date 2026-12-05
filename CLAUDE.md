# Cutline: instructions for AI agents

A local-first AI video editor for short-form video: a Go modular monolith (one binary) driven through MCP, a CLI, a local HTTP API and, later, a built-in chat; a TypeScript editor UI and motion-graphics templates come later.

## Read first

| Doc | What |
|---|---|
| `docs/SYSTEM_DESIGN.md` | Architecture, module rules, the render pipeline |
| `docs/BUILD_PLAN.md` | Phases with checkboxes: what is done, what is next |
| `docs/adr/` | Decisions and why |
| `CONSTRAINTS.md` | The quality bar; never lower it |
| `docs/MARKET_AUDIT.md` | Competitors, gaps, open-source building blocks and their licences |
| `docs/STATUS_LOG.md` | Dated history, newest first |

## Rules that bite

- **Module boundaries** (`tools/archcheck`, run by `make check`):
  - A module uses another module only through `modules/<other>/api`.
  - Only `cmd/` wires modules.
  - `pkg/` never imports `modules/`.
  - `internal/domain` is pure: no exec, HTTP, SQL, storage or SDKs.
  - Only `pkg/config` reads environment variables.
  - Only `modules/agent` imports LLM SDKs.
- **New operation** = `ops.New(...)` in the module's `internal/transport`, registered via the module's `Operations()`. Then run `make contracts` and commit `contracts/ops.json`. Never hand-write an MCP tool, CLI command or HTTP route.
- **Outside programs** run only through `pkg/procx`: args as a list, never a shell, always a timeout.
- **State + event** go in one transaction: `outbox.Add(ctx, tx, …)`. Consumers that change state use `bus.OnceTx`.
- **Tables:** each module owns its tables, prefixed with its name, migrated from its own `migrations/` folder.
- **Logs** go to stderr only: in `cutline mcp`, stdout is the protocol.
- **Licences:** never copy code from AGPL/GPL projects (OpenChatCut, Robust Video Matting) and don't depend on Remotion. Allowed licences: MIT, Apache-2.0, BSD, ISC, Unlicense. See `docs/MARKET_AUDIT.md`.

## Workflow

Plan row → work → `make check` green → tick `docs/BUILD_PLAN.md` → record decisions in `docs/adr/` → add a line to `docs/STATUS_LOG.md` → commit (Conventional Commits).
