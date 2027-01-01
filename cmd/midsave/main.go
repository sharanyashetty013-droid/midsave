package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"time"
)

// version is set at release time by GoReleaser via
// -ldflags "-X main.version=...".
var version = "dev"

// currentVersion returns the build-time version. Without one, it falls back
// to the version Go records in the binary (e.g. from `go install ...@v0.1.0`),
// and finally to "dev".
func currentVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return version
}

// runResult is one crash run, for --json output.
//
// Fields below the existing set (Mode through TraceSource) are power-cut only
// and use omitempty so kill-mode JSON output is byte-identical to the
// pre-v2 shape.
type runResult struct {
	Run           int    `json:"run"`
	OK            bool   `json:"ok"`
	FinishedEarly bool   `json:"finishedEarly,omitempty"`
	KilledAfterMs int64  `json:"killedAfterMs"`
	Message       string `json:"message,omitempty"`

	Mode        string `json:"mode,omitempty"`
	CrashSeq    uint64 `json:"crashSeq,omitempty"`
	CrashSide   string `json:"crashSide,omitempty"`
	Strategy    string `json:"strategy,omitempty"`
	TraceSource string `json:"traceSource,omitempty"`
}

// report is the whole result, for --json output.
//
// Mode and Strategy are power-cut only and use omitempty so kill-mode output
// is unchanged.
type report struct {
	Seed          int64       `json:"seed"`
	Runs          int         `json:"runs"`
	Failed        int         `json:"failed"`
	FinishedEarly int         `json:"finishedEarly,omitempty"`
	Results       []runResult `json:"results"`

	Mode     string `json:"mode,omitempty"`
	Strategy string `json:"strategy,omitempty"`
}

func supportsColor() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func colorize(text, color string) string {
	if !supportsColor() {
		return text
	}
	return color + text + "\033[0m"
}

func main() {
	app := flag.String("app", "", "app to crash-test")
	check := flag.String("check", "", "program that checks the data")
	clean := flag.String("clean", "", "file to delete before each run")
	keepBrokenDir := flag.String("keep-broken", "", "directory to save a copy of the --clean file from each broken run")
	runs := flag.Int("runs", 10, "how many times to crash it")
	seed := flag.Int64("seed", 0, "random seed to replay a run (0 = pick a new one)")
	minWait := flag.Duration("min-wait", 200*time.Millisecond, "shortest time before the kill")
	maxWait := flag.Duration("max-wait", 2200*time.Millisecond, "kill before this much time has passed")
	showVersion := flag.Bool("version", false, "print the version and exit")
	quiet := flag.Bool("quiet", false, "show only the summary and failure details")
	jsonOut := flag.Bool("json", false, "print the result as JSON")
	mode := flag.String("mode", "kill", "execution mode: kill (default) or power-cut")
	tracePath := flag.String("trace", "", "trace file for power-cut replay")
	strategy := flag.String("strategy", "barrier", "crash-point strategy for power-cut: barrier (default) or any")
	flag.Parse()
	if *showVersion {
		fmt.Println("midsave", currentVersion())
		return
	}

	// Validate mode flags before checking required args, so bad flag combos
	// are reported as usage errors (exit 2) rather than missing-arg errors.
	if *mode != "kill" && *mode != "power-cut" {
		fmt.Printf("unknown --mode: %q (want kill or power-cut)\n", *mode)
		os.Exit(2)
	}
	if *mode == "kill" {
		if *tracePath != "" {
			fmt.Println("--trace is only valid in --mode power-cut")
			os.Exit(2)
		}
		if *strategy != "" && *strategy != "barrier" {
			fmt.Println("--strategy is only valid in --mode power-cut")
			os.Exit(2)
		}
	}

	if *keepBrokenDir != "" && *clean == "" {
		fmt.Fprintln(os.Stderr, "--keep-broken requires --clean")
		os.Exit(2)
	}

	// In kill mode and power-cut live mode, --app is required.
	// In power-cut replay mode (--trace given), --app is not used.
	needApp := *mode == "kill" || *tracePath == ""
	if *check == "" || (needApp && *app == "") {
		fmt.Println("usage: midsave --app <program> --check <checker> [--clean <file>] [--keep-broken <dir>] [--runs N] [--seed N] [--min-wait 200ms] [--max-wait 2200ms] [--mode kill|power-cut] [--trace <file>] [--strategy barrier|any] [--quiet] [--json] [--version]")
		os.Exit(2)
	}
	if *minWait < 0 || *maxWait-*minWait < time.Millisecond {
		fmt.Println("--max-wait must be at least 1ms more than --min-wait, and --min-wait cannot be negative")
		os.Exit(2)
	}
	if *seed == 0 {
		*seed = time.Now().UnixNano()
	}

	if *mode == "power-cut" {
		code := runPowerCut(powerCutOptions{
			app:           *app,
			check:         *check,
			clean:         *clean,
			keepBrokenDir: *keepBrokenDir,
			runs:          *runs,
			seed:          *seed,
			jsonOut:       *jsonOut,
			quiet:         *quiet,
			tracePath:     *tracePath,
			strategy:      *strategy,
		})
		if code != 0 {
			os.Exit(code)
		}
		return
	}

	// Existing kill-mode path below is unchanged.
	rng := rand.New(rand.NewSource(*seed))
	if !*jsonOut && !*quiet {
		fmt.Println("seed:", *seed)
	}

	failed := 0
	finishedEarlyCount := 0
	var results []runResult
	for i := 1; i <= *runs; i++ {
		os.Remove(*clean) // fresh start each run

		appParts := strings.Fields(*app)
		cmd := exec.Command(appParts[0], appParts[1:]...)
		ownGroup(cmd)
		if err := cmd.Start(); err != nil { // 1. start the app
			fmt.Println("could not start app:", err)
			os.Exit(1)
		}

		wait := *minWait + time.Duration(rng.Intn(int((*maxWait-*minWait)/time.Millisecond)))*time.Millisecond
		done := make(chan error, 1)
		go func() {
			done <- cmd.Wait()
		}()

		timer := time.NewTimer(wait)
		var finishedEarly bool
		select {
		case <-done: // 2. app exited before the random wait elapsed
			timer.Stop()
			finishedEarly = true
		case <-timer.C: // 3. wait elapsed, kill it
			killTree(cmd)
			<-done
		}

		if finishedEarly {
			finishedEarlyCount++
			results = append(results, runResult{
				Run:           i,
				OK:            false,
				FinishedEarly: true,
				Message:       "app finished before kill",
			})
			if !*jsonOut && !*quiet {
				fmt.Printf("run %d: app finished before kill\n", i)
			}
			continue
		}

		checkParts := strings.Fields(*check)
		out, err := exec.Command(checkParts[0], checkParts[1:]...).Output()
		// 4. run the checker, keep what it prints
		msg := strings.TrimSpace(string(out))

		if err == nil {
			results = append(results, runResult{Run: i, OK: true, KilledAfterMs: wait.Milliseconds()})
			if !*jsonOut && !*quiet {
				fmt.Printf("run %d: %s\n", i, colorize("ok", "\033[32m"))
			}
		} else if _, ok := err.(*exec.ExitError); ok {
			failed++
			results = append(results, runResult{Run: i, OK: false, KilledAfterMs: wait.Milliseconds(), Message: msg})
			if !*jsonOut {
				fmt.Printf("run %d: %s (killed after %v): %s\n", i, colorize("BROKEN", "\033[31m"), wait, msg)
			}
			if err := keepBroken(*keepBrokenDir, *clean, i); err != nil {
				fmt.Fprintf(os.Stderr, "could not keep broken file for run %d: %v\n", i, err)
				os.Exit(1)
			}
		} else {
			fmt.Println("could not run checker:", err)
			os.Exit(1)
		}
	}

	// 5. with --json, print one neat result for other programs (like Jira) to read
	if *jsonOut {
		out, _ := json.MarshalIndent(report{
			Seed:          *seed,
			Runs:          *runs,
			Failed:        failed,
			FinishedEarly: finishedEarlyCount,
			Results:       results,
		}, "", "  ")
		fmt.Println(string(out))
		if failed > 0 || finishedEarlyCount == *runs {
			os.Exit(1)
		}
		return
	}

	fmt.Printf("\n%d of %d runs lost or broke data\n", failed, *runs)
	if finishedEarlyCount > 0 {
		fmt.Printf("%d of %d runs finished before kill (not crash-tested)\n", finishedEarlyCount, *runs)
	}
	if failed > 0 {
		fmt.Printf("replay these exact crash times with: --seed %d\n", *seed)
		os.Exit(1)
	}
	if finishedEarlyCount == *runs {
		fmt.Println("all runs finished before kill (nothing was crash-tested)")
		os.Exit(1)
	}
}
