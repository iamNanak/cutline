# 0004: Prove module isolation with a build script, not per-module Dockerfiles (for now)

- Status: accepted (2026-12-06). This changes the original plan, which said every module ships its own Dockerfile.

## Context

The point of a per-module Dockerfile was to prove a module can be built with only the shared platform code and its own folder. In the local-first phases no module is deployed as a container, and Docker builds are slow to run on every check.

## Decision

`scripts/modcheck.sh` (part of `make check` and CI) copies only `go.mod`/`go.sum`, `pkg/`, every module's `api/` and the module itself into an empty folder, then builds and vets the module there. This is exactly the cut a Dockerfile or a separate repo would make.

A module gets a real Dockerfile when it is first deployed on its own (Phase 7, starting with `render` and `vision`).

## Consequences

- The isolation guarantee is checked on every `make check`, quickly and without Docker.
- No unused Dockerfiles to keep in step with the code.
