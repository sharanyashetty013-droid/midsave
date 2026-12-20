# Midsave v2 - Baseline Audit

> Recorded before any v2 code lands, so the parent issue (#12) has a factual reference for the current CLI, report schema, CI pipeline, and structural constraints.

## Repository facts

| Item              | Value                                                                                |
| ----------------- | ------------------------------------------------------------------------------------ |
| Module            | `github.com/sharanyashetty013-droid/midsave`                                         |
| `go.mod`          | `go 1.26.6` (note: `CONTRIBUTING.md` says "Go 1.22 or newer" — version drift to fix) |
| Entrypoint        | `cmd/midsave/main.go` — single file, all logic in `main()`                           |
| Tests             | `cmd/midsave/main_test.go` — re-exec pattern via `MIDSAVE_RUN_MAIN=1`                |
| Examples (Go)     | `examples/writer`, `examples/badwriter`, `examples/check`                            |
| Examples (Python) | `examples/python/writer.py`, `examples/python/check.py`                              |
| CI                | `.github/workflows/ci.yml` — Ubuntu + Windows matrix                                 |
| Release           | GoReleaser on `v*` tags (`.github/workflows/release.yml`)                            |
| Linter            | None configured (only `go vet`)                                                      |

## Current CLI surface (must remain compatible)

| Flag                          | Description                          |
| ----------------------------- | ------------------------------------ |
| `--app <program> [args...]`   | Application command (required)       |
| `--check <program> [args...]` | Integrity checker command (required) |
| `--clean <file>`              | Optional cleanup target              |
| `--runs N`                    | Number of runs; default `10`         |
| `--seed N`                    | Random seed; default `0` (random)    |
| `--json`                      | Enable JSON output                   |
| `--version`                   | Display version                      |

**Exit codes:**

- `0` - success.
- `1` - data failures or checker-run error.
- `2` - missing arguments or usage error.

## Current `--json` report schema

The existing JSON report schema must remain backward-compatible.

```go
type runResult struct {
    Run           int    `json:"run"`
    OK            bool   `json:"ok"`
    FinishedEarly bool   `json:"finishedEarly,omitempty"`
    KilledAfterMs int64  `json:"killedAfterMs"`
    Message       string `json:"message,omitempty"`
}

type report struct {
    Seed          int64       `json:"seed"`
    Runs          int         `json:"runs"`
    Failed        int         `json:"failed"`
    FinishedEarly int         `json:"finishedEarly,omitempty"`
    Results       []runResult `json:"results"`
}
```

V2 must **add** fields where necessary; it must not rename or remove existing fields.

## Seed reproducibility today

The current implementation initializes its random number generator using:

```go
rng := rand.New(rand.NewSource(*seed))
```

Then, for each run, it calculates the termination delay:

```go
wait := time.Duration(200+rng.Intn(2000)) * time.Millisecond
```

The **kill time** is deterministic given a seed. However, the application's progress at that wall-clock instant is not deterministic.

This is exactly the gap v2 aims to address by moving crash injection from wall-clock timing to explicitly modeled **persistence-operation boundaries**.

## Checker invocation contract

The current checker invocation follows this pattern:

```go
checkParts := strings.Fields(*check)
out, err := exec.Command(checkParts[0], checkParts[1:]...).Output()
msg := strings.TrimSpace(string(out))
```

Result handling:

- `err == nil` → `OK`
- `err` is `*exec.ExitError` → `BROKEN`, message = checker stdout
- Any other error → fatal error, exit code `1`

**Constraint for v2 (#18):**

The recovery engine must materialize the reconstructed post-crash state to the filesystem before invoking the checker.

This preserves the existing checker contract: the checker reads files such as `data.txt` and exits with `0` or a non-zero status.

The existing checker interface should not need to understand the internal recovery engine or persistence trace format.

## Structural constraints for v2

1. **Monolithic entrypoint:** `cmd/midsave/main.go` currently contains the application logic in a single file. V2 should introduce appropriately scoped packages under `internal/`, including:

   - `model` - persistence operations, state and invariants.
   - `trace` - persistence trace representation and serialization.
   - `recorder` - operation recording.
   - `durability` - volatile and durable state transitions.
   - `crash` - deterministic crash injection.
   - `recovery` - post-crash state reconstruction.
   - `report` - structured execution results.

   Extraction and integration must preserve existing process-kill behavior, verified by the existing tests.

2. **No linter configured:** Adding `golangci-lint` is proposed for PR 1 (Sub-issue #13), subject to repository-owner approval. It is not part of this baseline-audit PR.

3. **Cross-platform CI:** CI currently runs Linux and Windows. New power-cut simulation tests must be OS-agnostic and must not depend on real `fsync` behavior, POSIX-only syscalls or platform-specific filesystem guarantees.

4. **Existing buggy-app CI assertion:** The CI step named `Buggy app should be caught` asserts a non-zero exit from:

   ```bash
   midsave --app badwriter --check check --runs 10
   ```

   Power-cut mode must not disturb this existing behavior.

5. **Python examples:** Python reference workloads exist but are not currently exercised in CI. Whether v2 (#17) includes a Python SDK or Python workload parity remains an open question for the repository owner.

6. **Go version drift:** `go.mod` requires Go `1.26.6`, whereas `CONTRIBUTING.md` states Go `1.22 or newer`. This discrepancy should be addressed in a separate documentation PR.

## Test style

- Tests currently reside in a single file: `cmd/midsave/main_test.go`.
- Individual `TestXxx` functions are used; table-driven tests are not the predominant existing style.
- `TestMain` re-executes the test binary as the CLI using `MIDSAVE_RUN_MAIN=1`.
- Helper application modes include:
  - `helper-fast-exit`
  - `helper-sleep`
  - `helper-check-ok`

New tests should follow the existing subprocess-based testing approach where appropriate and avoid unnecessary external fixtures.

## Commit convention

Use lowercase imperative commit subjects, consistent with the repository's predominant convention.

Examples:

```text
add --json flag for machine-readable results
Detect when app finishes before kill (#5) (#11)
docs: add v2 baseline audit
```

## Open questions for the repository owner

- [ ] Should `golangci-lint` configuration be introduced in PR 1 (Sub-issue #13)?
- [ ] Is Python SDK or workload parity in scope for Sub-issue #17, or will v2 initially support Go instrumentation only?

## Baseline audit status

This document records the pre-v2 repository baseline.

Any changes to existing CLI behavior, JSON report fields, checker invocation semantics or process-termination behavior must be explicitly reviewed and covered by regression tests.

**Related tracking issue:** #12 - Midsave v2: Build a deterministic crash-consistency and power-cut testing engine.
