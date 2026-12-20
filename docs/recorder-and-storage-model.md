# Recorder and Storage Model

> Operation recorder and storage model for Midsave v2.  
> Implements Sub-issue #15. Depends on `internal/model` (#13) and `internal/trace` (#14).

## Purpose

The **recorder** receives persistence operations from an instrumented application and produces a validated `trace.Trace`.

The **storage model** is the runtime that applies operations to a `model.State`, tracking volatile and durable layers as the application runs.

These two components are deliberately separate:

- **Recorder:** Capture operations. Events in, trace out. Deterministic, ordered, and independent of I/O.
- **Storage model:** Simulate persistence. Operations in, state out. Used by replay and recovery.

Both are pure in-process components. Neither touches the filesystem, clocks, or randomness.

## Recorder

### Contract

The recorder implements the instrumentation contract defined in `docs/persistence-trace-format.md`.

```go
EmitWrite(target string, offset int64, payload []byte) model.Seq
EmitAppend(target string, payload []byte) model.Seq
EmitTruncate(target string, offset int64) model.Seq
EmitRename(target string, path string) model.Seq
EmitFsync(target string) model.Seq
```

Each call:

1. Assigns the next sequence number, starting at 1.
2. Appends an operation to the internal trace.
3. Returns the assigned sequence number.

`Emit*` calls are not thread-safe. The recorder is single-threaded by construction. An application that invokes instrumentation from multiple goroutines must serialize those calls itself. Using one recorder per goroutine and merging traces is outside the scope of v2.

### Guarantees

**Monotonic sequence numbers**

Every `Emit*` call receives the next sequence number.

**Call ordering**

The trace preserves the order in which `Emit*` methods are called.

**Determinism**

The same sequence of calls with the same arguments produces identical trace bytes.

**No side effects**

`Emit*` methods do not perform I/O, mutate application state, or access clocks or randomness.

**Validation on completion**

`Trace()` returns the recorded trace after validating it through `trace.Trace.Validate()`.

Validation provides defense in depth. Although malformed sequence ordering should be impossible through the recorder API, validation catches invalid traces before they are consumed by later components.

### Payload ownership

`Emit*` methods copy payload byte slices.

The caller may reuse or mutate its original slice after the method returns. The recorder must not retain an alias to caller-owned memory.

### API

```go
type Recorder struct {
    // Internal recorder state.
}

func NewRecorder() *Recorder

func (r *Recorder) EmitWrite(
    target string,
    offset int64,
    payload []byte,
) model.Seq

func (r *Recorder) EmitAppend(
    target string,
    payload []byte,
) model.Seq

func (r *Recorder) EmitTruncate(
    target string,
    offset int64,
) model.Seq

func (r *Recorder) EmitRename(
    target string,
    path string,
) model.Seq

func (r *Recorder) EmitFsync(
    target string,
) model.Seq

func (r *Recorder) Trace() (*trace.Trace, error)

func (r *Recorder) Len() int
```

`Trace()` returns a `*trace.Trace` containing:

- `Version = trace.Version`
- `Operations` containing the recorded operations
- An initially empty `Meta` map

Callers may populate `Meta` before marshaling the trace.

An empty recorder returns an error from `Trace()` rather than producing an empty trace.

## Storage Model

### Contract

The storage model wraps `model.State` and applies operations in sequence, stopping at a specified crash point.

It maintains the volatile and durable layers defined by the persistence model.

### API

```go
type StorageModel struct {
    // Internal storage model state.
}

func NewStorageModel() *StorageModel

func (m *StorageModel) Apply(op model.Operation) error

func (m *StorageModel) ApplyUntil(
    ops []model.Operation,
    cp model.CrashPoint,
) (*model.State, error)

func (m *StorageModel) State() *model.State

func (m *StorageModel) Reset()
```

### Apply

`Apply(op)` applies one operation to the volatile and durable layers through `model.State.Apply`.

It returns an error when the operation is malformed, such as an operation with an empty target or an invalid kind.

It does not validate sequence ordering. Sequence validation belongs to `trace.Trace.Validate()`.

### ApplyUntil

`ApplyUntil(ops, cp)` applies operations up to the specified crash point.

Crash point semantics:

| Crash point           | Operations applied         |
| --------------------- | -------------------------- |
| `CrashBefore{Seq: n}` | Operations with `Seq < n`  |
| `CrashAfter{Seq: n}`  | Operations with `Seq <= n` |

After applying the applicable operations:

1. Volatile state is discarded.
2. Durable state is retained.
3. The recovered state is returned directly as the first return value of `ApplyUntil`, along with an error if the crash point's `Seq` does not appear in `ops`.

The method returns:

- `(*model.State, nil)` when the crash point is found and recovery succeeds.
- `(nil, error)` when the crash point cannot be found or an operation cannot be applied.

This models a software-simulated interruption without terminating a real process or relying on operating-system power-loss behavior.

### Guarantees

**Determinism**

The same operation sequence and crash point produce the same recovered state.

**Crash semantics**

A crash discards volatile state. Durable state contains only the data promoted by completed persistence barriers before the crash point.

**No filesystem access**

The storage model operates entirely on in-memory bytes. It never writes to disk.

Materializing recovered state to the filesystem belongs to the recovery engine in #16 and subsequent CLI integration in #18.

## Interaction with the Rest of Midsave v2

The recorder and storage model occupy separate stages of the v2 pipeline.

```text
Instrumented Application
         |
         | Emit*
         v
      Recorder
         |
         | Trace()
         v
     trace.Trace
         |
         | Operations + CrashPoint
         v
    StorageModel
         |
         | ApplyUntil()
         v
     model.State
         |
         v
  Recovery Engine (#16)
         |
         | Materialize recovered state
         v
  Existing Integrity Checker
         |
         v
      --check
```

The recorder runs during a live application run. The storage model runs during replay.

They do not need to run together in the same process for the same run, although using both in tests is valid.

## Non-goals

The following are intentionally outside the scope of this implementation:

- **Thread safety:** The recorder is single-threaded. Concurrent instrumentation calls must be serialized by the application.
- **Recording actual I/O:** The recorder captures persistence intent. The application's own writes and flushes still happen independently.
- **Crash-point selection:** The crash injection engine in #16 selects deterministic crash points using a trace and seed.
- **Filesystem materialization:** The recovery engine in #16 handles materializing recovered state to disk.
- **Trace file management:** Reading and writing trace files belongs to CLI integration in #18. The recorder produces in-memory traces, while `trace.Marshal()` handles serialization.

## Dependencies

| Component                 | Responsibility                                                         |
| ------------------------- | ---------------------------------------------------------------------- |
| `internal/model` (#13)    | Persistence operations, volatile and durable state, recovery semantics |
| `internal/trace` (#14)    | Versioned trace representation, serialization, and validation          |
| `internal/recorder` (#15) | Captures operations and produces validated traces                      |
| `internal/storage` (#15)  | Applies operations and simulates crash behavior                        |
| Recovery engine (#16)     | Reconstructs and materializes recovered state                          |
| CLI integration (#18)     | Exposes power-cut execution through the CLI                            |

## Definition of Done

- [x] Recorder assigns monotonically increasing sequence numbers.
- [x] All five persistence operation types are supported.
- [x] Payloads are copied to prevent caller memory aliasing.
- [x] Recorded traces pass `trace.Trace.Validate()`.
- [x] Identical instrumentation calls produce identical traces.
- [x] Storage model applies operations through `model.State`.
- [x] `CrashBefore` and `CrashAfter` semantics are tested.
- [x] Volatile state is discarded after a simulated crash.
- [x] Durable state survives recovery.
- [x] Components operate without filesystem, clock, or random dependencies.
- [x] Tests pass on Windows and Linux.
- [x] Existing process-termination behavior remains unchanged.
