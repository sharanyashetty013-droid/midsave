# Crash-Consistency Model

> Formal model and durability semantics for Midsave v2 power-cut testing.
> Implements Sub-issue #13. Every later v2 package (`trace`, `recorder`,
> `durability`, `crash`, `recovery`) depends on the types and rules defined
> here.

## Scope

Midsave v2 simulates power cuts in **software**, at **persistence boundaries**
in an application's own operation stream. It does **not** claim to reproduce
physical power failures, filesystem behavior, or device-controller behavior.
See "Non-goals" in #12.

## Core concepts

### Persistence operation

An application emits a **persistence operation** whenever it intends to make a
change durable. The model recognizes five kinds:

| Kind       | Meaning                                                   |
| ---------- | --------------------------------------------------------- |
| `Write`    | Write `Payload` to `Target` at `Offset`                   |
| `Append`   | Append `Payload` to `Target`                              |
| `Truncate` | Truncate `Target` to `Offset`                             |
| `Rename`   | Rename `Target` to `Path`                                 |
| `Fsync`    | Durability barrier for `Target` (or all targets if empty) |

Each operation carries:

- `Seq` - monotonic logical clock, assigned by the recorder
- `Kind` - one of the five above
- `Target` - logical file/key name (opaque string)
- `Offset` - byte offset or length where applicable
- `Payload` - bytes (for `Write` / `Append`) or new path (for `Rename`)

### Volatile vs durable state

- **Volatile state** - the state of the model _after_ an operation has been
  applied to the volatile layer but _before_ a durability barrier has
  promoted it. A crash discards volatile state.
- **Durable state** - the state that has been promoted by an `Fsync` barrier.
  A crash preserves durable state exactly as of the last completed barrier.

`State` holds both layers. Every operation mutates volatile state. A barrier
promotes the current volatile state for the affected target(s) into durable
state.

### Crash point

A **crash point** is a position in the operation stream at which a simulated
crash is injected. Crash points are addressed by `Seq` and a side:

- `Before(seq)` - crash occurs before operation `seq` is applied
- `After(seq)` - crash occurs after operation `seq` is applied, before the
  next operation

Crash injection at `Before(seq)` or `After(seq)` yields a recovered state
defined by the recovery semantics below.

### Durability barrier

An `Fsync` operation is a **durability barrier** for its `Target`. Barriers are
the _only_ mechanism that promotes volatile state into durable state. No other
operation has durability semantics.

### Recovery semantics

Given a crash point, the recovered state is:

1. **Durable state** as of the last completed barrier at or before the crash
   point, plus
2. **Volatile state** discarded - anything not promoted is lost.

This is intentionally conservative: it models the "worst case" where a crash
loses everything not yet fsynced. Recovery does **not** attempt to roll
forward.

### Invariants

An **invariant** is a predicate over recovered state that must hold for the run
to be considered valid. Invariants are supplied by the application's checker
(existing `--check` contract) and, for the model package, by Go tests. The
`Invariant` interface is the contract.

### Determinism guarantees

Given the same:

- trace (ordered operations + barriers),
- seed (for crash-point selection), and
- crash point,

the model MUST produce identical volatile state, durable state, and recovered
state. No wall-clock time, no randomness, no filesystem behavior enters the
model. This is the property v2 is built around.

## Glossary

| Term                | Definition                                                   |
| ------------------- | ------------------------------------------------------------ |
| **Operation**       | A single persistence intent emitted by the application       |
| **Barrier**         | An `Fsync` operation that promotes volatile → durable        |
| **Volatile state**  | State not yet made durable; lost on crash                    |
| **Durable state**   | State promoted by a completed barrier; survives crash        |
| **Crash point**     | A position in the operation stream where a crash is injected |
| **Recovered state** | State reconstructed after a simulated crash                  |
| **Invariant**       | A predicate over recovered state that must hold              |
| **Trace**           | The ordered sequence of operations recorded from a run       |

## Invariant examples (used in tests)

- **No torn records** - every `Append` of a complete line is either fully
  present in durable state or fully absent; a partial line is never durable.
- **Monotonic sequence** - recovered records are numbered 1..N with no gaps.
- **Barrier completeness** - durable state equals volatile state at the last
  completed barrier.

These map directly to the existing `examples/check` and
`examples/python/check.py` checkers.
