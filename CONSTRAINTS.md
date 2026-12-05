# Constraints: the quality bar

This is a contract. A change may raise the bar; lowering any line needs an explicit decision recorded in `docs/adr/`.

## Floor (never)

- No new `//nolint`, `//lint:ignore` or skipped tests (`t.Skip` only with a platform build tag reason).
- No deleted or weakened assertions to make a test pass.
- No stubs, fake success paths or bare `TODO`s (a TODO names a BUILD_PLAN item).
- No lowered thresholds in this file or in `.golangci.yml`.

## Gates (`make check`, also in CI on Linux and macOS)

| # | Dimension | Bar | Enforced by |
|---|---|---|---|
| 1 | Formatting | gofmt + goimports clean | `golangci-lint` formatters |
| 2 | Static checks | 0 issues | `go vet`, `golangci-lint` (errcheck, staticcheck, gosec, errorlint, revive…) |
| 3 | Function size | cyclomatic complexity ≤ 15; ≤ 80 lines / 50 statements | `gocyclo`, `funlen` |
| 4 | Tests | all pass with `-race`; no network in unit tests | `go test -race` |
| 5 | Coverage | ≥ 80 % of changed lines; ≥ 90 % for `timeline` domain and `render` compiler | review, `make cover` (CI gate from Phase 1) |
| 6 | Module boundaries | rules R1–R6 | `tools/archcheck` |
| 7 | Module isolation | every module builds with only `pkg/`, `*/api` and itself | `scripts/modcheck.sh` |
| 8 | Contracts | `contracts/ops.json` matches the registry | `TestContractIsUpToDate` |
| 9 | Dependencies | `go mod tidy` clean; licences in the allow-list (MIT, Apache-2.0, BSD, ISC, Unlicense) | `make tidy-check`; licence check from Phase 1 |
| 10 | Subprocesses | every call has a timeout and cancel; args never through a shell | `pkg/procx` is the only runner (review) |
| 11 | Secrets | never printed; `config.Secret` for sensitive settings | `pkg/config` tests, review |
| 12 | Local API | listens on loopback only; checks Host and Origin | `pkg/ops/httpapi` tests |

## Known gaps (to close, with the phase)

- Coverage is not yet a CI gate (Phase 1).
- No licence scanner yet (Phase 1).
- The `serve` command's run loop is smoke-tested by hand, not by an automated test (Phase 1).
