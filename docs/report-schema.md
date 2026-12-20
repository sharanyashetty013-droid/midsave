# Report Schema

This document describes the JSON report structure emitted by Midsave in both process-kill and power-cut modes.

The report is produced by the `report` and `runResult` types in `cmd/midsave/main.go`.

## Overview

When `--json` is enabled, Midsave emits one JSON object per invocation.

The top-level object is a `report`. Each entry in its `results` array is a `runResult`.

## Top-level `report`

| Field           | Type          | Presence                          | Description                                                      |
| --------------- | ------------- | --------------------------------- | ---------------------------------------------------------------- |
| `seed`          | `int64`       | Always                            | Effective seed. An input seed of `0` is resolved to a timestamp. |
| `runs`          | `int`         | Always                            | Number of runs executed.                                         |
| `failed`        | `int`         | Always                            | Number of runs where the checker failed.                         |
| `finishedEarly` | `int`         | Kill mode, when greater than zero | Number of runs where the application exited before being killed. |
| `results`       | `[]runResult` | Always                            | Results for individual runs.                                     |
| `mode`          | `string`      | Power-cut mode only               | Execution mode: `"power-cut"`.                                   |
| `strategy`      | `string`      | Power-cut mode only               | Crash selection strategy: `"barrier"` or `"any"`.                |

## `runResult` entries

| Field           | Type     | Presence                   | Description                                                                |
| --------------- | -------- | -------------------------- | -------------------------------------------------------------------------- |
| `run`           | `int`    | Always                     | Run index, starting at 1.                                                  |
| `ok`            | `bool`   | Always                     | Whether the checker passed.                                                |
| `finishedEarly` | `bool`   | Kill mode, when true       | Whether the application exited before the kill.                            |
| `killedAfterMs` | `int64`  | Always                     | Kill timing in kill mode; `0` in power-cut mode.                           |
| `message`       | `string` | When present               | Checker output or failure reason.                                          |
| `mode`          | `string` | Power-cut mode only        | Execution mode: `"power-cut"`.                                             |
| `crashSeq`      | `uint64` | Power-cut mode, when known | Selected crash-point sequence number.                                      |
| `crashSide`     | `string` | Power-cut mode, when known | Crash position: `"before"` or `"after"`.                                   |
| `strategy`      | `string` | Power-cut mode only        | Strategy used for this run.                                                |
| `traceSource`   | `string` | Power-cut mode only        | `"recorded"` for live application recording or `"replayed"` for `--trace`. |

## Examples

### 1. Kill mode: successful run

```json
{
  "seed": 42,
  "runs": 1,
  "failed": 0,
  "results": [
    {
      "run": 1,
      "ok": true,
      "killedAfterMs": 847
    }
  ]
}
```

### 2. Kill mode: application exits early

```json
{
  "seed": 42,
  "runs": 1,
  "failed": 0,
  "finishedEarly": 1,
  "results": [
    {
      "run": 1,
      "ok": false,
      "finishedEarly": true,
      "killedAfterMs": 0,
      "message": "app finished before kill"
    }
  ]
}
```

### 3. Kill mode: checker detects corruption

```json
{
  "seed": 42,
  "runs": 1,
  "failed": 1,
  "results": [
    {
      "run": 1,
      "ok": false,
      "killedAfterMs": 1187,
      "message": "BROKEN at line 24 found: 2"
    }
  ]
}
```

### 4. Power-cut replay: successful run

```json
{
  "seed": 42,
  "runs": 1,
  "failed": 0,
  "results": [
    {
      "run": 1,
      "ok": true,
      "killedAfterMs": 0,
      "mode": "power-cut",
      "crashSeq": 2,
      "crashSide": "after",
      "strategy": "barrier",
      "traceSource": "replayed"
    }
  ],
  "mode": "power-cut",
  "strategy": "barrier"
}
```

### 5. Power-cut live recording: checker detects corruption

```json
{
  "seed": 42,
  "runs": 1,
  "failed": 1,
  "results": [
    {
      "run": 1,
      "ok": false,
      "killedAfterMs": 0,
      "message": "BROKEN at line 4 found: ",
      "mode": "power-cut",
      "crashSeq": 5,
      "crashSide": "after",
      "strategy": "barrier",
      "traceSource": "recorded"
    }
  ],
  "mode": "power-cut",
  "strategy": "barrier"
}
```

## Backward compatibility

Midsave v2 preserves the existing kill-mode JSON contract.

- Existing v1 fields retain their names and types.
- `killedAfterMs` is always present, including in power-cut mode where its value is `0`.
- New power-cut-specific fields use `omitempty`.
- Power-cut fields are not emitted in kill mode.
- The top-level `mode` and `strategy` fields are emitted only in power-cut mode.
- `finishedEarly` remains optional and is emitted only when applicable.

This allows existing consumers of kill-mode JSON reports to continue working without requiring changes.

## Field interpretation

### `crashSeq`

Identifies the sequence number of the operation selected by the crash engine.

### `crashSide`

Describes where the simulated crash occurs relative to the selected operation:

- `before`: crash before applying the selected operation.
- `after`: crash after applying the selected operation.

### `traceSource`

Identifies how the persistence trace entered the power-cut pipeline:

- `recorded`: generated by a live instrumented application.
- `replayed`: loaded from a trace file using `--trace`.

### `killedAfterMs`

This field retains its original name for backward compatibility.

In process-kill mode, it records the elapsed time before termination. In power-cut mode, it is `0` because the crash is simulated at an operation boundary rather than at a wall-clock time.
