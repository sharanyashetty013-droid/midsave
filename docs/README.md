# Midsave documentation

| Document                                                           | Scope                                                 |
| ------------------------------------------------------------------ | ----------------------------------------------------- |
| [baseline-audit.md](baseline-audit.md)                             | v2 baseline audit (current CLI, report, CI before v2) |
| [crash-consistency-model.md](crash-consistency-model.md)           | Formal crash-consistency model (#13)                  |
| [persistence-trace-format.md](persistence-trace-format.md)         | Versioned trace format v1 (#14)                       |
| [recorder-and-storage-model.md](recorder-and-storage-model.md)     | Recorder and storage model (#15)                      |
| [crash-injection-and-recovery.md](crash-injection-and-recovery.md) | Crash injection and recovery engines (#16)            |
| [go-instrumentation-sdk.md](go-instrumentation-sdk.md)             | Go instrumentation SDK (#17)                          |
| [cli-power-cut-mode.md](cli-power-cut-mode.md)                     | CLI --mode power-cut (#18)                            |
| [report-schema.md](report-schema.md)                               | JSON report schema reference (#19)                    |

## Quickstart

- **Kill mode (existing):** midsave --app <program> --check <checker>
- **Power-cut replay:** midsave --mode power-cut --trace <file> --check <checker>
- **Power-cut live:** midsave --mode power-cut --app <instrumented-program> --check <checker>

## How the pieces fit

    Instrumented application (uses internal/sdk)
           |
           | emits persistence operations
           v
    recorder.Recorder --> trace.Trace
                              |
                              | crash.Engine.Select(trace, seed)
                              v
                         model.CrashPoint
                              |
                              | recovery.Recover(trace, cp)
                              v
                          model.State
                              |
                              | recovery.Materialize(state, cwd)
                              v
                       files on disk (data.txt, ...)
                              |
                              | existing --check contract
                              v
                        OK / BROKEN

## Package map

| Package           | Purpose                                                    |
| ----------------- | ---------------------------------------------------------- |
| internal/model    | Persistence operations, volatile/durable state, invariants |
| internal/trace    | Versioned trace format, wire encoding, validation          |
| internal/recorder | Operation recorder producing validated traces              |
| internal/storage  | Storage model applying operations and simulating crashes   |
| internal/crash    | Deterministic crash-point selection from trace + seed      |
| internal/recovery | Post-crash recovery and atomic materialization             |
| internal/sdk      | Application-facing Go instrumentation session              |
| cmd/midsave       | CLI entrypoint with kill and power-cut modes               |
