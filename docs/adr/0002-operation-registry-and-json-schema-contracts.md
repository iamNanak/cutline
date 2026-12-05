# 0002: One operation registry; JSON Schema from Go types as the contract

- Status: accepted (2026-12-06). This changes the original plan, which named protobuf/buf for contracts in Phase 0.

## Context

Cutline has four doors to the same capabilities: MCP (Claude/Codex), CLI, the local HTTP API for the editor UI, and the built-in chat. MCP tools *require* a JSON Schema for their input. The UI needs TypeScript types for the same inputs and outputs.

## Decision

- Each capability is an **operation** defined once with `ops.New[In, Out]`. The MCP server, CLI and HTTP API are generated from the registry (`pkg/ops/{mcpserver,cli,httpapi}`); the built-in chat will use it too.
- Input and output JSON Schemas are **inferred from the Go structs** (`github.com/google/jsonschema-go`). Field tags `jsonschema:"…"` are the descriptions the AI reads.
- The whole catalog is written to `contracts/ops.json` and kept in step by a test (`make contracts`). The UI's TypeScript types will be generated from it (Phase 4).
- **Protobuf/Connect is postponed** to the first real module split (Phase 7), for module-to-module calls over the network.

## Why not protobuf now

- MCP needs JSON Schema anyway. Protobuf would mean a second schema language and a converter, with no consumer in Phase 0–6 (everything is in one process).
- One source of truth (Go types) means the operation, its validation, the MCP schema and the UI types cannot disagree.

## Consequences

- Input is validated against the schema and then strictly decoded (unknown fields are rejected), so the AI gets a clear `invalid_input` error.
- Fields without `omitempty` are required, and the schema says so.
- Errors carry a code (`invalid_input`, `not_found`, `failed_precondition`, `unavailable`, `internal`), mapped once per transport. Internal details never reach users.
