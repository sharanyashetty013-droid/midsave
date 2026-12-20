# Crash Injection and Recovery

> Deterministic crash injection and post-crash recovery for Midsave v2.
> Implements Sub-issue #16. Depends on `internal/model` (#13), `internal/trace` (#14), `internal/recorder` (#15), and `internal/storage` (#15).

## Purpose

Two engines complete the software-simulated power-cut path:

- **Crash injection engine:** Given a trace and a seed, deterministically selects a `model.CrashPoint`.
- **Recovery engine:** Given a trace and a crash point, reconstructs the recovered state and materializes it to the filesystem so the existing `--check` contract works unchanged.

Together, they turn a recorded trace into a testable post-crash filesystem state.

No real process is killed. No physical power failure is simulated.

## Crash Injection Engine

### Contract

```go
type Strategy int

const (
    StrategyAny Strategy = iota
    StrategyBarrier
)

type Engine struct {
    // Internal strategy configuration.
}

func NewEngine(strategy Strategy) *Engine

func (e *Engine) Select(
    trace *trace.Trace,
    seed int64,
) (model.CrashPoint, error)
```

`Select(trace, seed)` returns a crash point deterministically derived from:

- The trace's operations, including sequence numbers and operation kinds.
- The supplied seed.
- The configured crash strategy.

### Determinism Guarantee

The same trace, seed, and strategy must always produce the same crash point.

The engine must not depend on:

- Wall-clock time.
- Global random number generator state.
- Map iteration order.
- Uncontrolled external state.

Use a locally scoped random number generator:

```go
rng := rand.New(rand.NewSource(seed))
```

This ensures independent calls with different seeds do not interfere with one another.

### Strategy Semantics

**StrategyAny**

Select any operation sequence number from the trace, then randomly select either `CrashBefore` or `CrashAfter`.

**StrategyBarrier**

Select an operation whose kind is `fsync`, then randomly select either `CrashBefore` or `CrashAfter`.

This strategy specifically exercises durability promotion boundaries.

If the trace contains no fsync operations, `Select` returns an error. A barrier strategy without barriers is a misconfigured run.

### Crash Point Validity

Every returned crash point must satisfy:

- Its sequence number exists in `trace.Operations`.
- Its side is either `model.CrashBefore` or `model.CrashAfter`.
- It complies with the configured strategy.

### Non-goals

- Selecting multiple crash points in a single call.
- Weighting crash points based on operation frequency or proximity to barriers.
- Reproducing operating-system scheduling or physical power-loss timing.

Strategies are deliberately coarse for v2.

## Recovery Engine

### Contract

```go
type Recovery struct {
    // Internal recovery configuration.
}

func NewRecovery() *Recovery

func (r *Recovery) Recover(
    tr *trace.Trace,
    cp model.CrashPoint,
) (*model.State, error)

func (r *Recovery) Materialize(
    state *model.State,
    dir string,
) error
```

### Recover

`Recover(trace, cp)`:

1. Passes `trace.Operations` and the selected crash point to `storage.ApplyUntil`.
2. Reconstructs the state at the simulated interruption boundary.
3. Returns the recovered `*model.State`.

It does not access the filesystem.

### Materialize

`Materialize(state, dir)` writes the recovered durable state into the specified directory.

Requirements:

1. Write only entries from the durable state.
2. Do not materialize volatile data.
3. Create parent directories when necessary.
4. Use `filepath.Join(dir, target)` to resolve target paths.
5. Write each target atomically using a temporary file in the same directory.
6. Rename the temporary file into its final location after the write succeeds.
7. Return errors with the offending target path.

Atomic per-target writes ensure that a failed write does not leave a partially written destination file where the checker expects a complete file.

The implementation must clean up temporary files when a write or rename fails.

### Why Materialize to Disk?

The existing integrity checker contract, documented in the baseline audit, is:

- The checker runs as a subprocess.
- It reads files such as `data.txt` from its working directory.
- It exits with status 0 for valid data and a non-zero status for broken data.
- It may print a diagnostic message to standard output.

The recovery engine preserves this contract.

After materialization, the working directory contains the recovered durable state. The existing checker can run unchanged.

There is no need for a new checker interface or power-cut awareness inside the checker.

### Determinism Guarantee

The same trace and crash point must produce identical recovered state.

The same recovered state and destination directory must produce identical final file contents after successful materialization.

Temporary filenames must not affect the final recovered output.

### Error Handling

`Recover` returns an error if storage replay fails, including:

- A crash point that does not exist in the trace.
- A malformed operation.
- An invalid trace or unsupported schema, where validation is performed by the caller or recovery boundary.

`Materialize` returns an error if any filesystem operation fails, identifying the affected target.

If materialization fails after earlier targets have been written, those earlier targets may remain in place.

Materialization is not transactional across multiple targets in v2.

### Non-goals

- Cross-target transactional materialization.
- Preserving original file modes, ownership, or timestamps. Materialized files use permissions `0644`, subject to the process umask.
- Reproducing filesystem-specific metadata or hardware persistence guarantees.
- Cleaning up files the checker does not expect. Cleanup belongs to CLI integration and the existing `--clean` behavior in #18.

Target names are application-provided logical paths. The implementation must ensure that resolved paths remain within the supplied destination directory. Path traversal outside that directory must be rejected.

## Integration with the Rest of Midsave v2

```text
                  trace.Trace
                       |
                       |
              seed     |
                |      |
                v      v
             CrashEngine.Select()
                       |
                       v
                  CrashPoint
                       |
                       v
              Recovery.Recover()
                       |
                       v
                 model.State
                       |
                       v
           Recovery.Materialize()
                       |
                       v
                Files on disk
                       |
                       v
          Existing --check subprocess
                       |
                       v
                   OK / BROKEN
```

The CLI in #18 will wire this pipeline together:

1. Record or load a persistence trace.
2. Select a deterministic crash point.
3. Replay the trace through the storage model.
4. Recover the durable state.
5. Materialize recovered files.
6. Invoke the existing integrity checker.

## Testing Strategy

### Crash Injection Engine

Tests must cover:

- Identical trace, seed, and strategy produce identical crash points.
- Different seeds can produce different crash points, without treating this as a guaranteed property for every pair of seeds.
- `StrategyBarrier` returns an error when no fsync operations exist.
- `StrategyBarrier` always selects an fsync operation.
- Returned sequence numbers exist in the trace.
- Returned sides are valid.
- Invalid strategies and empty traces return errors.

### Recovery Engine

Tests must cover:

- Identical trace and crash point produce identical recovered state.
- Materialization writes durable files.
- Volatile-only data is not materialized.
- Parent directories are created when necessary.
- Successful atomic writes leave no temporary files.
- Failed writes clean up temporary files where possible.
- Empty durable state materializes nothing.
- Target paths cannot escape the destination directory.
- Files are written with the documented permissions, subject to umask.

### Integration

An integration test should:

1. Record operations using the recorder.
2. Obtain a validated trace.
3. Select a crash point using the crash engine.
4. Recover state using the recovery engine.
5. Materialize the durable state.
6. Verify the resulting files using a checker-like validation.

All tests must run on Windows and Linux without depending on actual power loss or platform-specific filesystem guarantees.

## Definition of Done

- [ ] Crash engine selects deterministic crash points.
- [ ] Both `StrategyAny` and `StrategyBarrier` are implemented.
- [ ] Invalid traces, strategies, and missing barriers return errors.
- [ ] Recovery replays operations through the storage model.
- [ ] Recovered state contains only data durable at the selected crash point.
- [ ] Materialization writes durable files to the destination directory.
- [ ] Materialization uses atomic per-target writes.
- [ ] Temporary files are cleaned up on failure where possible.
- [ ] Path traversal outside the destination directory is rejected.
- [ ] Existing checker contract remains unchanged.
- [ ] Unit and integration tests pass on Windows and Linux.
- [ ] `go vet ./...`, `go test ./...`, and `go build ./...` succeed.
- [ ] Existing process-termination behavior remains unchanged.
