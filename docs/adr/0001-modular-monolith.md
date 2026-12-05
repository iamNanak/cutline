# 0001: A modular monolith in one Go binary

- Status: accepted (2026-12-06)

## Context

Cutline runs on the user's own computer first, and later partly in the cloud (render and vision services, team features). A local app must install as one thing and start instantly. The cloud phase needs some modules to run as separate services.

## Decision

One Go module and one binary (`cmd/cutline`), split inside into modules (`modules/<name>`) with hard boundaries:
- `api/` public, `internal/` private
- a wiring package used only by `cmd/`
- own config, own tables and migrations
- events through the outbox

Rules R1–R6 are enforced by `tools/archcheck`, and `scripts/modcheck.sh` proves each module builds alone.

## Why

- **Microservices now:** would make a local install heavy (many processes, ports, upgrades) for no benefit to one user on one machine.
- **A plain monolith:** splitting it later means untangling everything.
- **A modular monolith with enforced rules:** keeps today simple, and makes a later split a wiring and config change: swap an in-process implementation for a network client behind the same interface.

## Consequences

- Every cross-module call goes through a small interface owned by the caller (a little more code now).
- Boundary violations fail CI, not code review.
- When a module is split, its tables move with it; nothing else reads them.
