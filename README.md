<div align="center">

# midsave

### Your app saves data. What happens if it dies _mid-save_?

**midsave kills your app mid-save, hundreds of times, and shows you when your data breaks.**

[Website](https://sharanyashetty013-droid.github.io/midsave/) · [Quick start](#quick-start) · [Real results](#tested-on-real-tools) · [GitHub Action](#use-it-in-github-actions) · [Contributing](CONTRIBUTING.md)

![CI](https://github.com/sharanyashetty013-droid/midsave/actions/workflows/ci.yml/badge.svg)
![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white)
![Windows](https://img.shields.io/badge/Windows-supported-0078D6?logo=windows&logoColor=white)
![macOS](https://img.shields.io/badge/macOS-supported-000000?logo=apple&logoColor=white)
![Linux](https://img.shields.io/badge/Linux-supported-FCC624?logo=linux&logoColor=black)
![License](https://img.shields.io/badge/license-MIT-green)
![PRs welcome](https://img.shields.io/badge/PRs-welcome-ff69b4)

![midsave catching a torn write](docs/demo.gif)

_Demo: `badwriter`, an example app that is broken on purpose._

</div>

## The problem

You pay ₹500. Your phone dies halfway through.  
The money left your account. The shop never got it.

That's a **crash in the middle of a save**, and almost nobody tests for it, because testing it by hand means crashing your app over and over and checking the data every time.

**midsave does that for you. Automatically. In one command.**

## Quick start

With Go installed:

```bash
go install github.com/sharanyashetty013-droid/midsave/cmd/midsave@latest
midsave --app <your-app> --check <your-checker> --runs 100
```

Your app keeps saving. Your checker exits `0` if the data is fine. midsave does the killing.

### See it break in 60 seconds

```bash
git clone https://github.com/sharanyashetty013-droid/midsave.git
cd midsave

go build -o bin/badwriter.exe ./examples/badwriter
go build -o bin/check.exe ./examples/check

go run ./cmd/midsave --app bin/badwriter.exe --check bin/check.exe --clean data.txt --runs 10
```

> On Mac/Linux, drop the `.exe`.

## Tested on real tools

| Tool | Runs | Failed | What happened |
| --- | --- | --- | --- |
| rclone 1.76.1 | 300 | 5 | Config file missing in 4, the 5th is unexplained. Matches a [known bug](https://github.com/rclone/rclone/issues/10076) |
| klog | 300 | 0 | Survived this test |
| AWS CLI 2.44.8 | 500 | 0 | Survived this test |

All run on Windows 11 in process-kill mode. Kill times are random, so your numbers will differ. Zero failures means a tool survived **this** test, not that it can never lose data.

## See it catch a bug

Same checker. Two apps. One is safe, one has a hidden bug.

<table>
<tr>
<th>Safe app</th>
<th>Buggy app</th>
</tr>
<tr>
<td>

```text
run 1:  ok
run 2:  ok
run 3:  ok
run 4:  ok
run 5:  ok
run 6:  ok
run 7:  ok
run 8:  ok
run 9:  ok
run 10: ok

0 of 10 runs lost or broke data
```

</td>
<td>

```text
run 1:  ok
run 2:  BROKEN
run 3:  BROKEN
run 4:  ok
run 5:  BROKEN
run 6:  BROKEN
run 7:  ok
run 8:  BROKEN
run 9:  BROKEN
run 10: BROKEN

7 of 10 runs lost or broke data
```

</td>
</tr>
</table>

The buggy app writes each number in two steps. Kill it in between and you get **half a number** on disk: a _torn write_.

midsave also tells you **exactly where** it broke, and how to replay it:

```text
seed: 42
run 2: BROKEN (killed after 1.187s): BROKEN at line 24 found: 2

replay these exact crash times with: --seed 42
```

The app was writing `24`, but only the `2` reached the disk.

## How it works

### Process-kill mode

```text
       ┌──────────────┐
       │ start app    │
       └──────┬───────┘
              ▼
       ┌──────────────┐
       │ wait random  │   ← could be 0.2s, could be 2s
       └──────┬───────┘
              ▼
       ┌──────────────┐
       │ kill it      │   ← no warning, no cleanup
       └──────┬───────┘
              ▼
       ┌──────────────┐
       │ run checker  │   ← is the data still okay?
       └──────┬───────┘
              ▼
         ok or BROKEN
              │
              └── repeat × N
```

You bring a **checker**: any program that exits `0` if the data is fine, and anything else if it's broken. Only you know what "correct" means for your app, so you decide.

For example, this checker passes only if `data.txt` holds 1, 2, 3… with no half-written line:

```go
package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	data, _ := os.ReadFile("data.txt") // a missing file counts as empty
	lines := strings.SplitAfter(string(data), "\n")
	for i, l := range lines[:len(lines)-1] {
		if l != fmt.Sprintf("%d\n", i+1) {
			os.Exit(1)
		}
	}
	if lines[len(lines)-1] != "" {
		os.Exit(1) // half-written line
	}
}
```

## Use it in GitHub Actions

Build your app and checker first, then add:

```yaml
- uses: sharanyashetty013-droid/midsave@main
  with:
    app: bin/app
    check: bin/check
    runs: "50"
```

The step fails when your data breaks.

## CLI flags

| Flag         | What it does                                 | Default   |
| ------------ | -------------------------------------------- | --------- |
| `--app`      | Program to crash-test                        | Required  |
| `--check`    | Program that checks the recovered data       | Required  |
| `--clean`    | File to delete before each run               | None      |
| `--keep-broken DIR` | Snapshot the `--clean` file before the checker runs; keep it only for a BROKEN result. Each session uses its own timestamped subfolder: `DIR/<session>/run-N` (N starts at 1), so DIR can be reused. Requires `--clean`. | Off |
| `--quiet`    | Show summaries and failure details only. JSON output is unchanged. | `false` |
| `--runs`     | Number of test runs                          | `10`      |
| `--seed`     | Reproduce deterministic crash selection      | Random    |
| `--min-wait` | shortest time before the kill | `200ms` |
| `--max-wait` | kill before this much time passes | `2200ms` |
| `--json`     | Print the result as JSON                     | `false`   |
| `--version`  | Print version and exit                       |           |
| `--mode`     | Execution mode: `kill` or `power-cut`        | `kill`    |
| `--trace`    | Trace file to replay in power-cut mode       | None      |
| `--strategy` | Crash selection strategy: `barrier` or `any` | `barrier` |

`--trace` and `--strategy` are power-cut-specific options.

## Python example

On macOS or Linux with Python 3, start from the repository root:

```sh
go build -o bin/midsave ./cmd/midsave
work_dir="$(mktemp -d)"
cp bin/midsave examples/python/writer.py examples/python/check.py "$work_dir/"
cd "$work_dir"

./midsave --app ./writer.py --check ./check.py --clean data.txt --runs 3 --seed 7

MIDSAVE_TORN_WRITE=1 ./midsave --app ./writer.py --check ./check.py --clean data.txt --runs 3 --seed 7
```

The first run writes each full record in one call. The second pauses after writing the number and before writing the newline. The checker reports a broken record when the writer is killed during that pause. Both runs use a temporary copy so `--clean data.txt` only removes the example data.

On Windows (Git Bash), pass the command with its arguments in quotes:

```sh
go build -o bin/midsave.exe ./cmd/midsave
mkdir -p /tmp/mstest
cp bin/midsave.exe examples/python/*.py /tmp/mstest/
cd /tmp/mstest

./midsave.exe --app "python writer.py" --check "python check.py" --clean data.txt --runs 3 --seed 7

MIDSAVE_TORN_WRITE=1 ./midsave.exe --app "python writer.py" --check "python check.py" --clean data.txt --runs 3 --seed 7
```

`--app` and `--check` can take commands with arguments, so you can test apps in different languages, such as `"node app.js"`.

## Download

Grab the latest version from the [Releases page](https://github.com/sharanyashetty013-droid/midsave/releases/latest):

| Your computer        | Download                            |
| -------------------- | ----------------------------------- |
| Windows (most PCs)   | `midsave_x.x.x_windows_amd64.zip`   |
| Mac (Apple M1/M2/M3) | `midsave_x.x.x_darwin_arm64.tar.gz` |
| Mac (Intel)          | `midsave_x.x.x_darwin_amd64.tar.gz` |
| Linux                | `midsave_x.x.x_linux_amd64.tar.gz`  |

Unzip it and run:

```bash
midsave --app <your-app> --check <your-checker>
```

> **Note:** midsave isn't code-signed yet, so Windows may show "Windows protected your PC". Click **More info → Run anyway**. On Mac, right-click → **Open** the first time.

## Power-cut mode

Process-kill mode is the default. Power-cut mode **simulates** losing power at a chosen storage operation, for Go apps that use the midsave SDK.

<details>
<summary><b>How power-cut mode works</b></summary>

```text
 Instrumented application
          │
          │ persistence operations
          ▼
   Recorder and trace
          │
          ▼
    Crash selection
          │
          ▼
   Simulated crash
          │
          ▼
  Durable-state recovery
          │
          ▼
  Materialize recovered files
          │
          ▼
     Existing checker
          │
          ▼
      OK / BROKEN
```

The Go instrumentation SDK records persistence operations such as writes, appends, truncations, renames, and fsync barriers.

The crash engine selects a reproducible crash point. The recovery engine reconstructs the durable state and materializes it for validation using the same checker contract.

Midsave v2 introduces **deterministic, software-simulated power-cut testing**.

The original process-kill mode terminates an application at a selected wall-clock time. Power-cut mode takes a different approach: it simulates a crash at a specific persistence-operation boundary in an instrumented application's operation stream.

It then reconstructs the durable state, materializes the recovered files, and runs your existing checker.

Two ways to use it:

**1. Replay an existing trace**

```bash
midsave --mode power-cut \
  --trace trace.json \
  --check ./bin/check \
  --runs 10 \
  --seed 42 \
  --strategy barrier
```

**2. Record operations from a live instrumented Go application**

```bash
midsave --mode power-cut \
  --app ./bin/safewriter \
  --check ./bin/check \
  --runs 10 \
  --seed 42 \
  --strategy barrier
```

Your app records each step next to the real one, then saves the recording to the path midsave gives it in `MIDSAVE_TRACE_OUT`:

```go
package main

import (
	"os"

	"github.com/sharanyashetty013-droid/midsave/sdk"
)

func main() {
	s := sdk.Start()
	defer s.Close()

	f, err := os.OpenFile("data.txt", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		panic(err)
	}
	defer f.Close()

	rec := []byte("1\n")
	if _, err := f.Write(rec); err != nil {
		panic(err)
	}
	s.Append("data.txt", rec)
	if err := f.Sync(); err != nil {
		panic(err)
	}
	s.Fsync("data.txt")

	if path := os.Getenv("MIDSAVE_TRACE_OUT"); path != "" {
		if err := s.Save(path); err != nil {
			panic(err)
		}
	}
}
```

Power-cut mode supports two crash-selection strategies:

| Strategy  | Behavior                                                         |
| --------- | ---------------------------------------------------------------- |
| `barrier` | Selects a crash point around an `fsync` durability barrier.      |
| `any`     | Selects a crash point around any recorded persistence operation. |

A seed makes crash-point selection deterministic for reproducible testing.

See the [documentation index](docs/README.md) for the architecture, trace format, instrumentation SDK, recovery model, CLI, and report schema.

</details>

## Doesn't this already exist?

Sort of, but not for everyday developers.

| Tool               | Who it's for                | Windows? | Setup           |
| ------------------ | --------------------------- | -------- | --------------- |
| CrashMonkey        | File system researchers     | No       | Heavy           |
| ALICE / Pathfinder | Academic research           | No       | Heavy           |
| LazyFS             | Storage experts             | No       | FUSE + config   |
| Jepsen             | Distributed systems experts | No       | Heavy           |
| **midsave**        | **Any developer**           | **Yes**  | **One command** |

## Limits

Midsave has two different execution modes, and they have different guarantees.

### Process-kill mode

Killing a process is not the same as a real power cut. Data your application has already handed to the operating system may still reach the disk when only the process dies.

Process-kill mode targets application-level failure scenarios, including:

- Data written in multiple steps, resulting in torn writes.
- Data still sitting in application memory.
- Unsafe file-replacement sequences.

### Power-cut mode

Power-cut mode is a **software simulation**, not a physical power failure.

Its current limitations include:

- It does not cut power to hardware or reproduce actual device failures.
- It models explicit persistence boundaries. `fsync` is the durability barrier in the current model.
- It does not simulate every filesystem, operating-system, or storage-controller behavior.
- Applications must explicitly emit persistence operations using the Go instrumentation SDK.
- The instrumentation SDK currently targets Go. Python and other language workloads can still use process-kill mode, but do not have a corresponding power-cut SDK.

These limitations define the current simulation boundary. They do not mean every real-world storage failure can be reproduced.

## Roadmap

- [x] Deterministic process-kill replay with `--seed`
- [x] Report which operation or line broke and why
- [x] JSON report output
- [x] Deterministic power-cut mode
- [x] Versioned persistence trace format
- [x] Recorder and volatile/durable storage model
- [x] Crash injection and recovery engine
- [x] Go instrumentation SDK and reference workloads
- [x] CLI integration for trace replay and live recording
- [x] Power-cut reporting and CI validation
- [x] GitHub Action for third-party repositories
- [ ] SQLite and PostgreSQL examples
- [ ] Instrumentation SDKs for additional languages
- [ ] Expanded filesystem and storage-device models

## Documentation

Technical documentation is available in [`docs/`](docs/README.md).

| Document                                                             | Description                                        |
| -------------------------------------------------------------------- | -------------------------------------------------- |
| [Baseline audit](docs/baseline-audit.md)                             | Original implementation and compatibility baseline |
| [Crash-consistency model](docs/crash-consistency-model.md)           | Persistence semantics and invariants               |
| [Trace format](docs/persistence-trace-format.md)                     | Versioned persistence trace format                 |
| [Recorder and storage model](docs/recorder-and-storage-model.md)     | Recording and durability simulation                |
| [Crash injection and recovery](docs/crash-injection-and-recovery.md) | Crash selection and recovery                       |
| [Go instrumentation SDK](docs/go-instrumentation-sdk.md)             | Application instrumentation                        |
| [CLI power-cut mode](docs/cli-power-cut-mode.md)                     | Power-cut CLI usage                                |
| [Report schema](docs/report-schema.md)                               | JSON output contract                               |

## Contributing

New to open source? Issues labelled **`good first issue`** are small, clear and ready to pick up. Every PR gets a reply within a day or two. See [CONTRIBUTING.md](CONTRIBUTING.md) to get set up.

## License

MIT. See [LICENSE](LICENSE).

<div align="center">

If midsave helped you, consider starring the repo.

Built by [Sharanya L Shetty](https://github.com/sharanyashetty013-droid)

</div>
