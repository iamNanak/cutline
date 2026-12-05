# Status log (newest first)

## 2026-12-06: Phase 0 done

- Repo created. Platform packages: `config`, `procx`, `storage`, `outbox`, `bus`, `ops` (+ MCP, CLI and HTTP transports).
- First module `system` with `doctor`.
- Boundary rules R1–R6 and the module isolation script.
- `make check` green: tidy, vet, golangci-lint (0 issues), tests with `-race`, boundaries, modcheck.
- Verified by running the binary on an M-series Mac:
  - `cutline doctor` reports ffmpeg/ffprobe missing (true on this Mac) with `brew install ffmpeg` as the fix.
  - `cutline serve` answers `POST /v1/ops/doctor` and rejects a foreign `Host`.
  - The MCP surface is tested over a real stdin/stdout session.
- Two changes from the original plan:
  - ADR 0002: JSON Schema contracts now, protobuf at the first split.
  - ADR 0004: an isolation script instead of per-module Dockerfiles.
- Known gaps (in CONSTRAINTS.md):
  - No coverage gate in CI yet.
  - No licence scanner yet.
  - `serve`'s run loop is only smoke-tested by hand.
  - Coverage per package: `cmd/cutline` 45%; `pkg/bus` 41% on its own, because its idempotency code is tested from the outbox tests.
