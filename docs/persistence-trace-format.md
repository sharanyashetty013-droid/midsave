# Persistence Trace Format (v1)

> Versioned trace schema and instrumentation contract for Midsave v2.
> Implements Sub-issue #14. Depends on the model from #13 (`internal/model`).

## Purpose

A trace is the ordered sequence of persistence operations an application emits during a run.

The recorder writes it. The durability engine, crash injection engine, and recovery engine consume it.

Traces are the unit of reproducibility:

**Same trace + same seed + same crash point = identical recovered state.**

## Versioning

- The schema carries a top-level `version` integer.
- Version 1 is the initial supported schema.
- Readers must reject unsupported versions.
- Additive changes to optional fields do not require a version bump.
- Removing, renaming, or changing the meaning of an existing field requires a version bump.
- A trace with a version greater than the reader supports must return an explicit error.

## Wire format

Traces use JSON encoded as UTF-8.

Both compact JSON and pretty-printed JSON are valid inputs.

The writer should produce deterministic output with stable field ordering and no trailing newline.

### Top-level object

```json
{
  "version": 1,
  "operations": [],
  "meta": {
    "app": "writer",
    "run": "1"
  }
}
```

| Field      | Type    | Required | Meaning                                        |
| ---------- | ------- | -------- | ---------------------------------------------- |
| version    | integer | Yes      | Schema version. Currently 1.                   |
| operations | array   | Yes      | Ordered persistence operations.                |
| meta       | object  | No       | Optional metadata that must not affect replay. |

### Operation object

```json
{
  "seq": 1,
  "kind": "write",
  "target": "data.txt",
  "offset": 0,
  "payload": "MQo=",
  "path": ""
}
```

| Field   | Type    | Required    | Meaning                                   |
| ------- | ------- | ----------- | ----------------------------------------- |
| seq     | integer | Yes         | Logical sequence number, starting at 1.   |
| kind    | string  | Yes         | Operation kind.                           |
| target  | string  | Yes         | Logical file or key.                      |
| offset  | integer | Conditional | Byte offset for write or truncate.        |
| payload | string  | Conditional | Base64-encoded bytes for write or append. |
| path    | string  | Conditional | Destination for rename.                   |

Supported operation kinds:

- `write`
- `append`
- `truncate`
- `rename`
- `fsync`

Payloads use Base64 so arbitrary bytes can round-trip losslessly through JSON.

## Validation rules

A trace is valid only when:

1. The version is supported.
2. The operations array is non-empty.
3. Sequence numbers start at 1 and increase strictly.
4. Every operation has a recognized kind.
5. Every operation has a non-empty target.
6. Rename operations have a non-empty destination path.
7. Write and append payloads contain valid Base64.
8. Write and truncate offsets are non-negative.
9. Required fields are present and have the correct types.

Validation failures must return a typed `trace.ValidationError` identifying the offending field or operation sequence and explaining the reason.

## Instrumentation contract

Applications submit persistence operations through a language-agnostic instrumentation contract.

The Go SDK in sub-issue #17 will implement this contract. Other languages may implement it independently.

The instrumentation interface exposes one operation per persistence operation kind:

```go
EmitWrite(target string, offset int64, payload []byte)
EmitAppend(target string, payload []byte)
EmitTruncate(target string, offset int64)
EmitRename(target string, destination string)
EmitFsync(target string)
```

Contract rules:

- Sequence numbers are assigned by the recorder, never by the application.
- Operation ordering follows the order in which operations are emitted.
- Instrumentation observes persistence intent. It does not perform the application's I/O.
- Applications remain responsible for their actual file operations.
- `fsync` represents a durability barrier and must be emitted at the corresponding persistence boundary.
- Given identical application behavior and inputs, instrumentation must produce an identical trace.
- Wall-clock timestamps, random identifiers, and memory addresses must not affect trace ordering or replay.

## Replay

Replay consumes a previously recorded trace.

It does not re-execute the application.

The replay pipeline:

1. Load the trace.
2. Validate its schema and operations.
3. Pass operations to the durability engine.
4. Select a deterministic crash point.
5. Reconstruct durable state.
6. Run the configured integrity checker.

## Test fixtures

`internal/trace/testdata/` contains shared JSON fixtures:

- `valid_minimal.json`: one write followed by fsync.
- `valid_full.json`: exercises all five operation kinds.
- `valid_rename.json`: writes a temporary file and renames it.
- `invalid_version.json`: unsupported schema version.
- `invalid_seq_order.json`: duplicate or out-of-order sequence.
- `invalid_kind.json`: unknown operation kind.
- `invalid_base64.json`: malformed payload.
- `invalid_missing_path.json`: rename with an empty destination.

Go tests and future external tooling can use these fixtures.

## Non-goals

- Encoding application-level transactions or business invariants.
- Modeling filesystem internals or hardware-specific persistence guarantees.
- Implementing the recorder or durability engine.
- Implementing compression or binary trace encoding.

JSON and Base64 are intentionally simple, inspectable, and portable.
