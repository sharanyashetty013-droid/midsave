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
type runResult struct {
	Run           int    `json:"run"`
	OK            bool   `json:"ok"`
	FinishedEarly bool   `json:"finishedEarly,omitempty"`
	KilledAfterMs int64  `json:"killedAfterMs"`
	Message       string `json:"message,omitempty"`
}

// report is the whole result, for --json output.
type report struct {
	Seed          int64       `json:"seed"`
	Runs          int         `json:"runs"`
	Failed        int         `json:"failed"`
	FinishedEarly int         `json:"finishedEarly,omitempty"`
	Results       []runResult `json:"results"`
}

func main() {
	app := flag.String("app", "", "app to crash-test")
	check := flag.String("check", "", "program that checks the data")
	clean := flag.String("clean", "", "file to delete before each run")
	runs := flag.Int("runs", 10, "how many times to crash it")
	seed := flag.Int64("seed", 0, "random seed to replay a run (0 = pick a new one)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	jsonOut := flag.Bool("json", false, "print the result as JSON")
	flag.Parse()
	if *showVersion {
		fmt.Println("midsave", currentVersion())
		return
	}
	if *app == "" || *check == "" {
		fmt.Println("usage: midsave --app <program> --check <checker> [--clean <file>] [--runs N] [--seed N] [--json] [--version]")
		os.Exit(2)
	}

	if *seed == 0 {
		*seed = time.Now().UnixNano()
	}
	rng := rand.New(rand.NewSource(*seed))
	if !*jsonOut {
		fmt.Println("seed:", *seed)
	}

	failed := 0
	finishedEarlyCount := 0
	var results []runResult
	for i := 1; i <= *runs; i++ {
		os.Remove(*clean) // fresh start each run

		appParts := strings.Fields(*app)
		cmd := exec.Command(appParts[0], appParts[1:]...)
		if err := cmd.Start(); err != nil { // 1. start the app
			fmt.Println("could not start app:", err)
			os.Exit(1)
		}

		wait := time.Duration(200+rng.Intn(2000)) * time.Millisecond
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
			_ = cmd.Process.Kill()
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
			if !*jsonOut {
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
			if !*jsonOut {
				fmt.Printf("run %d: ok\n", i)
			}
		} else if _, ok := err.(*exec.ExitError); ok {
			failed++
			results = append(results, runResult{Run: i, OK: false, KilledAfterMs: wait.Milliseconds(), Message: msg})
			if !*jsonOut {
				fmt.Printf("run %d: BROKEN (killed after %v): %s\n", i, wait, msg)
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
		if failed > 0 {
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
}
