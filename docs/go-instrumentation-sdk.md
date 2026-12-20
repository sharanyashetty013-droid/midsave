# Go Instrumentation SDK

> Go SDK for instrumenting applications with persistence operations.  
> Implements Sub-issue #17. Depends on `internal/recorder` (#15), `internal/trace` (#14), and `internal/model` (#13).

## Purpose

The SDK is the ergonomic layer applications use to emit persistence operations. It wraps `recorder.Recorder` with:

- A **session** concept: one recording session per application run, with an explicit lifecycle.
- A **sink interface**: allows applications to use different operation destinations without changing their instrumentation calls.
- **Nil-session safety**: allows instrumentation calls to become no-ops when recording is disabled.
- **Reference workloads**: demonstrates correct and incorrect persistence instrumentation patterns.

The SDK does not change the instrumentation contract defined in `docs/persistence-trace-format.md`. It is a thin, ergonomic wrapper around that contract.

## Design

### Session

A `Session` represents one recording run.

```go
type Session struct {
    // Internal session state.
}

func Start() *Session

func (s *Session) Write(
    target string,
    offset int64,
    payload []byte,
) model.Seq

func (s *Session) Append(
    target string,
    payload []byte,
) model.Seq

func (s *Session) Truncate(
    target string,
    offset int64,
) model.Seq

func (s *Session) Rename(
    target string,
    path string,
) model.Seq

func (s *Session) Fsync(target string) model.Seq

func (s *Session) Trace() (*trace.Trace, error)

func (s *Session) Save(path string) error

func (s *Session) Close() error
```

The session provides a higher-level API over the underlying recorder.

#### Lifecycle

A session follows this lifecycle:

1. `Start()` creates a new recording session.
2. `Write`, `Append`, `Truncate`, `Rename`, and `Fsync` emit persistence operations.
3. `Trace()` returns the validated recorded trace.
4. `Save(path)` serializes the trace and writes it to a file.
5. `Close()` closes the session and prevents further recording.

Each operation-emitting method returns the assigned `model.Seq`.

After a session is closed, further operation calls are no-ops and return sequence number `0`. This defensive behavior prevents instrumentation from crashing an application because of an already-closed session.

`Close()` should be safe to call more than once.

#### Nil-session safety

A nil `*Session` is a valid representation of a non-instrumented application.

```go
var s *sdk.Session

seq := s.Append("data.txt", []byte("x"))

// seq == 0
```

All operation-emitting methods on a nil session return `0` without recording anything.

This allows applications to invoke instrumentation unconditionally and pass a nil session when recording is disabled. Call sites do not need repeated `if s != nil` checks.

`Trace()` and `Save()` cannot produce a trace from a nil session and should return an error. `Close()` on a nil session should be safe and return nil.

#### Session guarantees

**Monotonic sequence numbers**

The underlying recorder assigns monotonically increasing sequence numbers to operations.

**Call ordering**

The session preserves the order in which instrumentation methods are invoked.

**Payload ownership**

Payload byte slices are copied by the underlying recorder. Callers may safely reuse their original slices after an operation returns.

**Validation**

`Trace()` delegates to the underlying recorder and returns a validated `*trace.Trace`.

**Single-threaded operation**

Sessions are single-threaded by construction, matching the underlying recorder. Applications emitting operations from multiple goroutines must serialize instrumentation calls themselves.

### Sink interface

The SDK defines a sink abstraction for recording persistence operations.

```go
type Sink interface {
    Record(op model.Operation) error
    Close() error
}
```

A sink receives persistence operations and handles their destination.

The interface allows applications to supply alternative implementations without changing the instrumentation contract.

Potential future implementations include:

- In-memory recording.
- File-backed recording.
- Remote operation collectors.

For v2, the shipped implementation uses the existing in-memory recorder. Remote sinks, asynchronous emission, and batching are outside the scope of this release.

The session owns its underlying recorder and exposes the ergonomic operation methods. The sink abstraction is an extension point, not a requirement for applications to implement custom storage.

### Trace persistence

`Save(path)` serializes the session's trace using the existing trace serialization format.

The operation is equivalent to:

1. Obtain the validated trace using `Trace()`.
2. Serialize it using `trace.Marshal()`.
3. Write the serialized bytes to the requested destination.

The saved file must remain compatible with the existing trace format and downstream trace consumers.

File-writing errors and trace validation errors must be returned to the caller.

The SDK does not introduce a new trace schema or serialization format.

## Reference workloads

Two reference workloads demonstrate correct and incorrect persistence instrumentation.

They live under:

```text
examples/
└── sdk/
    ├── safewriter/
    └── tornwriter/
```

| Workload     | Behavior                                                                  | Expected under power-cut testing                                                                    |
| ------------ | ------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| `safewriter` | Writes complete records and synchronizes them with a persistence barrier. | Recovered files contain complete records. The integrity checker passes.                             |
| `tornwriter` | Persists a partial record before completing it.                           | A crash between persistence barriers can expose a partial record. The integrity checker detects it. |

Both workloads use the SDK and demonstrate the same explicit instrumentation patterns expected from application developers.

### Correct pattern: barrier after a complete record

The safe workload writes a complete record and then records the corresponding persistence barrier.

```go
s := sdk.Start()
defer s.Close()

for i := 1; i <= 1000; i++ {
    rec := []byte(fmt.Sprintf("%d\n", i))

    if _, err := f.Write(rec); err != nil {
        // Handle write error.
    }

    s.Append("data.txt", rec)

    if err := f.Sync(); err != nil {
        // Handle sync error.
    }

    s.Fsync("data.txt")
}
```

The SDK calls follow the real I/O operations:

- `Append` records the application write.
- `Fsync` records the successful synchronization barrier.

A crash before the barrier may lose the latest record, but it must not produce a partially persisted record. A crash after the barrier retains the complete record.

The integrity checker validates the recovered file according to the workload's record format.

### Incorrect pattern: partial record persisted before completion

The torn workload deliberately creates a persistence state where part of a record is durable while the rest is not.

```go
s := sdk.Start()
defer s.Close()

for i := 1; i <= 1000; i++ {
    rec := fmt.Sprintf("%d\n", i)
    half := len(rec) / 2

    first := []byte(rec[:half])
    second := []byte(rec[half:])

    if _, err := f.Write(first); err != nil {
        // Handle write error.
    }

    s.Append("data.txt", first)

    if err := f.Sync(); err != nil {
        // Handle sync error.
    }

    s.Fsync("data.txt")

    // A crash after the first barrier can leave a partial record.

    if _, err := f.Write(second); err != nil {
        // Handle write error.
    }

    s.Append("data.txt", second)

    // No second barrier before the next crash opportunity.
}
```

The first half is persisted by the first barrier. The second half is recorded as a subsequent operation but is not yet protected by another barrier.

A crash after the first barrier and before a later barrier can therefore recover a file containing a partial record.

The integrity checker should detect this invalid record.

This workload demonstrates why application-level write ordering and persistence barriers matter. Recording two writes without an intervening barrier would not, by itself, make the first write durable.

## Instrumentation patterns

### Record operations after successful I/O

The SDK records persistence intent. It does not perform the application's actual filesystem operations.

Applications should emit the corresponding SDK operation after the real operation succeeds.

For example:

```go
if _, err := f.Write(payload); err != nil {
    return err
}

s.Append("data.txt", payload)
```

If the real operation fails, the corresponding SDK operation should not be recorded as successful.

### Match real synchronization barriers

The SDK's `Fsync` operation must correspond to a successful real synchronization operation.

```go
if err := f.Sync(); err != nil {
    return err
}

s.Fsync("data.txt")
```

This preserves the relationship between the application's real persistence behavior and the trace used by the crash simulation engine.

### Keep targets consistent

The target passed to the SDK must consistently identify the logical file or persistence target used by the reference workload and checker.

Inconsistent target names can produce traces that do not accurately represent the application's persistence behavior.

## Why this matters

The SDK makes power-cut testing practical for application authors.

**One import**

Applications can instrument persistence operations alongside their existing I/O calls.

**No-op instrumentation**

Applications can pass a nil session when recording is disabled. Operation-emitting calls return immediately without recording.

**Same trace format**

The SDK produces the existing `trace.Trace` representation. Crash injection, recovery, and validation consume the same trace format as hand-written traces.

**Reference workloads**

`safewriter` and `tornwriter` demonstrate how different persistence patterns affect recovered state.

**Reusable instrumentation**

The session API separates application instrumentation from trace storage and crash simulation.

## Integration with the Midsave v2 pipeline

The SDK is the application-facing entry point for persistence instrumentation.

```text
Instrumented Application
         |
         | Real I/O + SDK calls
         v
      sdk.Session
         |
         | recorder.Recorder
         v
      trace.Trace
         |
         | Crash-point selection
         v
    Crash Engine (#16)
         |
         | Selected CrashPoint
         v
    Storage Model (#15)
         |
         | Recovered model.State
         v
    Recovery Engine (#16)
         |
         | Materialize durable state
         v
  Existing Integrity Checker
```

The SDK is responsible for capturing persistence operations. It does not select crash points, recover state, or invoke the integrity checker directly.

The CLI integration in #18 will connect the trace produced by the SDK to the rest of the power-cut testing pipeline.

## Non-goals

The following are intentionally outside the scope of this implementation:

- **Automatic instrumentation:** Reflection, code generation, monkey-patching, and automatic filesystem interception are out of scope. Applications explicitly call the SDK.
- **Python SDK:** v2 ships Go instrumentation only. Existing Python workloads continue to work under process-kill mode.
- **Remote sinks:** The sink interface provides an extension point, but v2 ships only the in-memory recorder.
- **Batching and asynchronous emission:** Operations are recorded synchronously.
- **Thread-safe sessions:** Sessions are single-threaded. Applications must serialize concurrent instrumentation calls.
- **Replacing the existing CLI contract:** The SDK records traces. CLI integration in #18 drives the power-cut pipeline.
- **Physical power-cut testing:** The SDK and simulation pipeline do not cause actual hardware power failures.
- **Automatic filesystem writes:** The SDK records operations but does not replace the application's real I/O.

## Dependencies

| Component                        | Responsibility                                                    |
| -------------------------------- | ----------------------------------------------------------------- |
| `internal/model` (#13)           | Persistence operation definitions and state semantics             |
| `internal/trace` (#14)           | Versioned trace representation, serialization, and validation     |
| `internal/recorder` (#15)        | Operation capture and trace production                            |
| `internal/sdk` (#17)             | Application-facing instrumentation session                        |
| Crash and recovery engines (#16) | Deterministic crash selection and recovered-state materialization |
| CLI integration (#18)            | Power-cut execution and validation pipeline                       |

## Definition of Done

- [ ] SDK exposes a session lifecycle through `Start()` and `Close()`.
- [ ] All five persistence operations are available through the session API.
- [ ] Session operations delegate to the underlying recorder.
- [ ] Operation calls return monotonically increasing sequence numbers.
- [ ] Nil-session operation calls are safe no-ops returning `0`.
- [ ] Closed-session operation calls are safe no-ops returning `0`.
- [ ] `Trace()` returns a validated `*trace.Trace`.
- [ ] `Save(path)` serializes and writes the existing trace format.
- [ ] Sink interface is defined and its v2 implementation is available.
- [ ] Session behavior is documented as single-threaded.
- [ ] `safewriter` reference workload is implemented.
- [ ] `tornwriter` reference workload is implemented.
- [ ] Reference workloads demonstrate complete and partial persistence states.
- [ ] SDK tests cover session lifecycle, nil safety, closed-session behavior, and trace output.
- [ ] SDK tests pass on Windows and Linux.
- [ ] Existing process-kill behavior remains unchanged.
