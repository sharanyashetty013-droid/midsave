# CLI Power-Cut Mode

> Adds `--mode power-cut` to the Midsave CLI.  
> Implements Sub-issue #18. Depends on `internal/sdk` (#17), `internal/crash` (#16), `internal/recovery` (#16), `internal/trace` (#14), and `internal/model` (#13).

## Goal

Expose deterministic, software-simulated power-cut testing through the Midsave CLI without changing existing process-kill behavior.

The existing process-kill execution mode remains the default. Power-cut testing is an additive execution path selected explicitly through `--mode power-cut`.

The new mode connects the existing v2 components:

1. Instrumented application or recorded trace.
2. Trace loading and validation.
3. Deterministic crash-point selection.
4. Recovery of durable state.
5. Materialization of recovered state.
6. Execution of the existing integrity checker.
7. Reporting of the result.

This simulates interruption at a persistence operation. It does not cause an actual hardware power failure.

## CLI surface

### New flags

| Flag         | Type   | Default   | Description                                                                  |
| ------------ | ------ | --------- | ---------------------------------------------------------------------------- |
| `--mode`     | string | `kill`    | Execution mode: `kill` or `power-cut`.                                       |
| `--trace`    | string | Empty     | Path to a recorded trace JSON file for replay. Valid only in power-cut mode. |
| `--strategy` | string | `barrier` | Crash-point selection strategy: `barrier` or `any`.                          |

### Existing flags

The following flags retain their existing behavior:

- `--app`
- `--check`
- `--clean`
- `--runs`
- `--seed`
- `--json`
- `--version`

No existing flag changes meaning when the default execution mode is used.

### Flag validation

The CLI validates mode-specific arguments before starting execution.

| Invocation                            | Expected behavior                       |
| ------------------------------------- | --------------------------------------- |
| No `--mode`                           | Existing process-kill mode              |
| `--mode kill`                         | Existing process-kill mode              |
| `--mode power-cut`                    | New power-cut execution path            |
| `--mode invalid`                      | Usage error, exit code 2                |
| `--mode kill --trace file.json`       | Usage error, exit code 2                |
| `--mode kill --strategy any`          | Usage error, exit code 2                |
| `--mode power-cut --strategy barrier` | Power-cut using barrier selection       |
| `--mode power-cut --strategy any`     | Power-cut using any-operation selection |

Passing `--trace` or `--strategy` in kill mode is a usage error. These flags have no meaning in the existing process-kill execution path and should not be silently ignored.

## Execution paths

### Process-kill mode

```text
midsave --app ... --check ...
         |
         v
 Existing process-kill pipeline
         |
         v
 Existing integrity checker
         |
         v
 Existing report and exit behavior
```

When `--mode` is omitted or set to `kill`, the CLI executes the existing code path.

Backward-compatibility requirements:

- Existing process execution behavior remains unchanged.
- Existing output remains byte-identical for invocations that do not opt into power-cut mode.
- Existing JSON report fields retain their names and types.
- Existing exit codes remain unchanged.
- Existing process-kill tests must pass without modification.

The power-cut implementation must not introduce additional execution steps into this path.

### Power-cut mode

Power-cut mode supports two execution paths.

#### Trace replay

Trace replay is selected when `--trace` is provided.

Example:

```powershell
midsave --mode power-cut --trace trace.json --check "go run ./examples/check" --runs 10 --seed 42 --strategy barrier
```

Execution:

1. Load the trace file from `--trace`.
2. Deserialize the trace using the existing trace format.
3. Validate the trace before processing.
4. For each run from `1` through `--runs`:
   - Derive a deterministic per-run seed from `--seed` and the run number.
   - Select a crash point using `crash.Engine.Select(trace, seed)`.
   - Recover the state using `recovery.Recover(trace, cp)`.
   - Materialize the recovered state into the working directory using `recovery.Materialize`.
   - Execute the existing `--check` command against the materialized state.
   - Record the run result.
5. Produce the final report.
6. Return exit code `1` if any run fails, otherwise `0`.

The same trace and seed configuration must produce the same crash-point selections across repeated executions.

#### Live application recording

Live recording is selected when `--trace` is not provided.

Example:

```powershell
midsave --mode power-cut --app "go run ./examples/sdk/safewriter" --check "go run ./examples/check" --runs 10 --seed 42 --strategy barrier
```

Execution:

1. Perform the configured `--clean` operation.
2. Start the instrumented application as a subprocess.
3. Set the `MIDSAVE_TRACE_OUT` environment variable to a temporary trace-file path.
4. Wait for the application to exit normally. The CLI does not kill it.
5. Verify that the application completed successfully.
6. Load and validate the trace produced by the application.
7. For each configured run:
   - Derive a deterministic per-run seed from `--seed` and the run number.
   - Select a crash point using the configured strategy.
   - Recover the state using `recovery.Recover`.
   - Materialize the recovered state into the working directory.
   - Execute the existing `--check` command.
   - Record the run result.
8. Remove temporary trace files.
9. Produce the final report.
10. Return exit code `1` if any run fails, otherwise `0`.

The instrumented application runs to completion to produce its trace. The simulated crash is applied afterward during trace replay.

### Trace output convention

The CLI introduces the `MIDSAVE_TRACE_OUT` environment variable.

The CLI sets this variable to a temporary file path before launching an instrumented application.

SDK reference workloads use the variable to save their trace:

```go
tracePath := os.Getenv("MIDSAVE_TRACE_OUT")

if tracePath != "" {
    if err := s.Save(tracePath); err != nil {
        return err
    }
}
```

The application must save the trace before exiting.

The CLI then loads and validates the generated trace.

If the application does not produce a trace, writes an invalid trace, or exits unsuccessfully, the run must be reported as a failure.

Existing workloads that do not use `MIDSAVE_TRACE_OUT` remain unaffected. In process-kill mode, the variable is not required.

## Crash-point selection

Power-cut mode uses the existing `internal/crash` engine.

The supported strategies are:

| Strategy  | Behavior                                                     |
| --------- | ------------------------------------------------------------ |
| `barrier` | Selects a crash point associated with a persistence barrier. |
| `any`     | Selects a crash point at any eligible operation position.    |

The default strategy is `barrier`.

The CLI passes the selected strategy and deterministic seed to the crash engine.

The crash engine remains responsible for validating the trace and selecting a valid crash point. The CLI must not implement a second crash-selection algorithm.

The selected crash point contains:

- Operation sequence number.
- Crash side: before or after the selected operation.

The selected point is included in the power-cut run result.

## Recovery and materialization

After selecting a crash point, the CLI uses the existing recovery engine.

```text
trace.Trace
    |
    v
crash.Engine.Select()
    |
    v
model.CrashPoint
    |
    v
recovery.Recover()
    |
    v
model.State
    |
    v
recovery.Materialize()
    |
    v
Working directory
    |
    v
Existing integrity checker
```

The recovery engine reconstructs the durable state at the selected crash point.

Only recovered durable state is materialized.

The existing integrity checker runs against the materialized output using the existing `--check` contract.

The CLI does not introduce a new checker or change checker semantics.

## Report schema

The existing `report` and `runResult` structures gain optional power-cut fields.

Existing fields are retained. New power-cut fields use `omitempty`.

```go
type runResult struct {
    Run           int    `json:"run"`
    OK            bool   `json:"ok"`
    FinishedEarly bool   `json:"finishedEarly,omitempty"`
    KilledAfterMs int64  `json:"killedAfterMs"`
    Message       string `json:"message,omitempty"`

    // Power-cut fields:
    Mode        string `json:"mode,omitempty"`
    CrashSeq    uint64 `json:"crashSeq,omitempty"`
    CrashSide   string `json:"crashSide,omitempty"`
    Strategy    string `json:"strategy,omitempty"`
    TraceSource string `json:"traceSource,omitempty"`
}

type report struct {
    Seed          int64       `json:"seed"`
    Runs          int         `json:"runs"`
    Failed        int         `json:"failed"`
    FinishedEarly int         `json:"finishedEarly,omitempty"`
    Results       []runResult `json:"results"`

    // Power-cut fields:
    Mode     string `json:"mode,omitempty"`
    Strategy string `json:"strategy,omitempty"`
}
```

### New report fields

| Field         | Meaning                                 |
| ------------- | --------------------------------------- |
| `mode`        | Execution mode: `kill` or `power-cut`.  |
| `crashSeq`    | Selected operation sequence number.     |
| `crashSide`   | Crash position: `before` or `after`.    |
| `strategy`    | Crash selection strategy used.          |
| `traceSource` | Trace origin: `recorded` or `replayed`. |

`traceSource` distinguishes between a trace generated by a live instrumented application and a trace loaded from the `--trace` argument.

### Backward compatibility

- Existing JSON field names and types remain unchanged.
- New power-cut fields are omitted when not applicable.
- `KilledAfterMs` retains its existing JSON tag: `json:"killedAfterMs"`.
- `KilledAfterMs` is always present in JSON, including when its value is zero.
- Power-cut runs emit `killedAfterMs: 0`, distinguishable from process-kill results through the `mode` field.
- Power-cut report fields are populated only for power-cut executions.

The CLI must verify that existing process-kill JSON output remains byte-identical.

## Exit codes

The CLI retains the existing exit-code contract.

| Exit code | Meaning                             |
| --------- | ----------------------------------- |
| `0`       | Execution and validation succeeded. |
| `1`       | One or more runs failed.            |
| `2`       | Invalid arguments or usage error.   |

Examples of usage errors include:

- Unknown execution mode.
- Unknown crash-selection strategy.
- `--trace` used in kill mode.
- `--strategy` used in kill mode.
- Invalid combinations of required arguments.

Trace loading, validation, application execution, recovery, materialization, and checker failures are execution failures rather than usage errors.

## Backward compatibility guarantees

The following requirements are mandatory:

1. Default execution mode remains `kill`.
2. Omitting `--mode` runs the existing process-kill path.
3. Existing process-kill tests pass without modification.
4. Existing CLI flags retain their original semantics.
5. Existing JSON fields are not renamed or removed.
6. New JSON fields are additive and optional.
7. `KilledAfterMs` retains its existing JSON tag and remains present even when zero.
8. Existing reference workloads continue to work in kill mode.
9. Existing applications that do not use the SDK remain compatible with process-kill mode.
10. The `--version` output and missing-argument behavior remain unchanged.
11. The new power-cut implementation does not introduce changes to the existing process-kill execution path.

## Validation

### Existing tests

All existing tests in `cmd/midsave/main_test.go` must pass without modification.

The full repository test suite must continue to pass.

### New CLI tests

New tests cover:

- `--mode power-cut` with a fixture trace.
- Trace loading and validation.
- Deterministic crash-point selection.
- Barrier strategy.
- Any-operation strategy.
- Recovery and materialization.
- Checker execution against recovered output.
- `--mode power-cut` live recording with `examples/sdk/safewriter`.
- `--mode power-cut` live recording with `examples/sdk/tornwriter`.
- `--mode kill --trace` returns exit code `2`.
- `--mode kill --strategy` returns exit code `2`.
- Invalid mode returns exit code `2`.
- Invalid strategy returns exit code `2`.
- Power-cut JSON includes the relevant new fields.
- Kill-mode JSON omits power-cut fields.
- `killedAfterMs` remains present in kill-mode JSON, including zero-valued cases.
- Temporary trace files are cleaned up.
- Existing process-kill output remains unchanged.

### Cross-platform validation

The new implementation must pass on Windows and Linux CI.

Temporary-file handling, subprocess execution, environment-variable propagation, and path handling must work on both platforms.

## Non-goals

The following are intentionally outside the scope of this implementation:

- **Changing process-kill behavior:** Existing process-kill semantics remain unchanged.
- **Physical power-cut testing:** Power-cut mode is a software simulation, not a hardware power interruption.
- **New integrity checkers:** The existing `--check` contract is reused.
- **Multi-trace replay:** One trace is processed per invocation.
- **Trace editing:** The CLI does not modify recorded traces.
- **Streaming trace output:** The application writes the trace at the end of its run.
- **Strategy plugins:** v2 supports only `barrier` and `any`.
- **Automatic application instrumentation:** Applications explicitly use the Go SDK.
- **Changing existing report fields:** Existing report fields remain compatible.

## Definition of Done

- [x] `--mode` flag supports `kill` and `power-cut`.
- [x] Default mode remains `kill`.
- [x] Existing process-kill execution path remains unchanged.
- [x] `--trace` loads and validates an existing trace in power-cut mode.
- [x] `--strategy` supports `barrier` and `any`.
- [x] Per-run crash selection is deterministic.
- [x] Live application recording uses `MIDSAVE_TRACE_OUT`.
- [x] The CLI waits for instrumented applications to exit normally.
- [x] Recovery uses the existing recovery engine.
- [x] Recovered durable state is materialized before checking.
- [x] Existing `--check` contract is reused.
- [x] Power-cut results include crash metadata.
- [x] New JSON fields are additive and optional.
- [x] `KilledAfterMs` retains its existing JSON tag and serialization behavior.
- [x] Existing tests pass without modification.
- [x] New replay and live-recording tests pass.
- [x] Temporary trace files are cleaned up.
- [x] Windows and Linux CI pass.
- [x] Existing process-kill behavior remains unchanged.
