package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/sharanyashetty013-droid/midsave/internal/crash"
	"github.com/sharanyashetty013-droid/midsave/internal/model"
	"github.com/sharanyashetty013-droid/midsave/internal/recovery"
	"github.com/sharanyashetty013-droid/midsave/internal/trace"
)

// powerCutOptions configures a power-cut execution path.
type powerCutOptions struct {
	app           string
	check         string
	clean         string
	keepBrokenDir string
	runs          int
	seed          int64
	jsonOut       bool
	quiet         bool
	tracePath     string
	strategy      string
}

// parseStrategy maps a CLI string to a crash.Strategy.
func parseStrategy(s string) (crash.Strategy, error) {
	switch s {
	case "", "barrier":
		return crash.StrategyBarrier, nil
	case "any":
		return crash.StrategyAny, nil
	default:
		return 0, fmt.Errorf("unknown --strategy %q (want barrier or any)", s)
	}
}

// runPowerCut executes the power-cut path and returns the process exit code.
func runPowerCut(opts powerCutOptions) int {
	strategy, err := parseStrategy(opts.strategy)
	if err != nil {
		fmt.Println(err)
		return 2
	}
	if opts.tracePath != "" {
		return runPowerCutReplay(opts, strategy)
	}
	return runPowerCutLive(opts, strategy)
}

// runPowerCutReplay replays a recorded trace --runs times, selecting a
// deterministic crash point per run.
func runPowerCutReplay(opts powerCutOptions, strategy crash.Strategy) int {
	raw, err := os.ReadFile(opts.tracePath)
	if err != nil {
		fmt.Println("could not read trace:", err)
		return 1
	}
	tr, err := trace.Unmarshal(raw)
	if err != nil {
		fmt.Println("invalid trace:", err)
		return 1
	}

	if !opts.jsonOut && !opts.quiet {
		fmt.Println("seed:", opts.seed)
		fmt.Println("mode: power-cut")
		fmt.Println("trace:", opts.tracePath)
		fmt.Println("strategy:", strategy)
	}

	failed := 0
	var results []runResult
	engine := crash.NewEngine(strategy)
	rec := recovery.NewRecovery()

	for i := 1; i <= opts.runs; i++ {
		os.Remove(opts.clean)

		runSeed := opts.seed + int64(i)
		cp, err := engine.Select(tr, runSeed)
		if err != nil {
			results = append(results, runResult{
				Run:         i,
				OK:          false,
				Mode:        "power-cut",
				Strategy:    strategy.String(),
				TraceSource: "replayed",
				Message:     err.Error(),
			})
			failed++
			if !opts.jsonOut {
				fmt.Printf("run %d: FAILED to select crash point: %v\n", i, err)
			}
			continue
		}

		state, err := rec.Recover(tr, cp)
		if err != nil {
			results = append(results, runResult{
				Run:         i,
				OK:          false,
				Mode:        "power-cut",
				Strategy:    strategy.String(),
				TraceSource: "replayed",
				CrashSeq:    uint64(cp.Seq),
				CrashSide:   sideString(cp.Side),
				Message:     err.Error(),
			})
			failed++
			if !opts.jsonOut {
				fmt.Printf("run %d: FAILED to recover: %v\n", i, err)
			}
			continue
		}

		wd, err := os.Getwd()
		if err != nil {
			fmt.Println("could not get working directory:", err)
			return 1
		}
		if err := rec.Materialize(state, wd); err != nil {
			results = append(results, runResult{
				Run:         i,
				OK:          false,
				Mode:        "power-cut",
				Strategy:    strategy.String(),
				TraceSource: "replayed",
				CrashSeq:    uint64(cp.Seq),
				CrashSide:   sideString(cp.Side),
				Message:     err.Error(),
			})
			failed++
			if !opts.jsonOut {
				fmt.Printf("run %d: FAILED to materialize: %v\n", i, err)
			}
			continue
		}

		checkParts := strings.Fields(opts.check)
		out, err := exec.Command(checkParts[0], checkParts[1:]...).Output()
		msg := strings.TrimSpace(string(out))

		if err == nil {
			results = append(results, runResult{
				Run:         i,
				OK:          true,
				Mode:        "power-cut",
				Strategy:    strategy.String(),
				TraceSource: "replayed",
				CrashSeq:    uint64(cp.Seq),
				CrashSide:   sideString(cp.Side),
			})
			if !opts.jsonOut && !opts.quiet {
				fmt.Printf("run %d: ok (crash at seq %d %s)\n", i, cp.Seq, sideString(cp.Side))
			}
		} else if _, ok := err.(*exec.ExitError); ok {
			failed++
			results = append(results, runResult{
				Run:         i,
				OK:          false,
				Mode:        "power-cut",
				Strategy:    strategy.String(),
				TraceSource: "replayed",
				CrashSeq:    uint64(cp.Seq),
				CrashSide:   sideString(cp.Side),
				Message:     msg,
			})
			if !opts.jsonOut {
				fmt.Printf("run %d: BROKEN (crash at seq %d %s): %s\n", i, cp.Seq, sideString(cp.Side), msg)
			}
			if err := keepBroken(opts.keepBrokenDir, opts.clean, i); err != nil {
				fmt.Fprintf(os.Stderr, "could not keep broken file for run %d: %v\n", i, err)
				return 1
			}
		} else {
			fmt.Println("could not run checker:", err)
			return 1
		}
	}

	emitReport(opts, "power-cut", strategy.String(), failed, results)
	if failed > 0 {
		return 1
	}
	return 0
}

// runPowerCutLive records a trace from an instrumented app then runs the
// replay pipeline on it. The app writes its trace to the path in the
// MIDSAVE_TRACE_OUT environment variable.
func runPowerCutLive(opts powerCutOptions, strategy crash.Strategy) int {
	if !opts.jsonOut && !opts.quiet {
		fmt.Println("seed:", opts.seed)
		fmt.Println("mode: power-cut")
		fmt.Println("strategy:", strategy)
	}

	failed := 0
	var results []runResult
	engine := crash.NewEngine(strategy)
	rec := recovery.NewRecovery()

	for i := 1; i <= opts.runs; i++ {
		os.Remove(opts.clean)

		tmp, err := os.CreateTemp("", "midsave-trace-*.json")
		if err != nil {
			fmt.Println("could not create trace temp file:", err)
			return 1
		}
		tracePath := tmp.Name()
		tmp.Close()

		appParts := strings.Fields(opts.app)
		cmd := exec.Command(appParts[0], appParts[1:]...)
		cmd.Env = append(os.Environ(), "MIDSAVE_TRACE_OUT="+tracePath)

		if out, err := cmd.CombinedOutput(); err != nil {
			results = append(results, runResult{
				Run:         i,
				OK:          false,
				Mode:        "power-cut",
				Strategy:    strategy.String(),
				TraceSource: "recorded",
				Message:     strings.TrimSpace(string(out)),
			})
			failed++
			if !opts.jsonOut {
				fmt.Printf("run %d: app failed: %v\n%s\n", i, err, out)
			}
			os.Remove(tracePath)
			continue
		}

		raw, err := os.ReadFile(tracePath)
		if err != nil {
			results = append(results, runResult{
				Run:         i,
				OK:          false,
				Mode:        "power-cut",
				Strategy:    strategy.String(),
				TraceSource: "recorded",
				Message:     "no trace produced by app: " + err.Error(),
			})
			failed++
			if !opts.jsonOut {
				fmt.Printf("run %d: no trace produced by app: %v\n", i, err)
			}
			os.Remove(tracePath)
			continue
		}

		tr, err := trace.Unmarshal(raw)
		if err != nil {
			results = append(results, runResult{
				Run:         i,
				OK:          false,
				Mode:        "power-cut",
				Strategy:    strategy.String(),
				TraceSource: "recorded",
				Message:     "invalid trace: " + err.Error(),
			})
			failed++
			if !opts.jsonOut {
				fmt.Printf("run %d: invalid trace: %v\n", i, err)
			}
			os.Remove(tracePath)
			continue
		}

		runSeed := opts.seed + int64(i)
		cp, err := engine.Select(tr, runSeed)
		if err != nil {
			results = append(results, runResult{
				Run:         i,
				OK:          false,
				Mode:        "power-cut",
				Strategy:    strategy.String(),
				TraceSource: "recorded",
				Message:     err.Error(),
			})
			failed++
			if !opts.jsonOut {
				fmt.Printf("run %d: FAILED to select crash point: %v\n", i, err)
			}
			os.Remove(tracePath)
			continue
		}

		state, err := rec.Recover(tr, cp)
		if err != nil {
			results = append(results, runResult{
				Run:         i,
				OK:          false,
				Mode:        "power-cut",
				Strategy:    strategy.String(),
				TraceSource: "recorded",
				CrashSeq:    uint64(cp.Seq),
				CrashSide:   sideString(cp.Side),
				Message:     err.Error(),
			})
			failed++
			if !opts.jsonOut {
				fmt.Printf("run %d: FAILED to recover: %v\n", i, err)
			}
			os.Remove(tracePath)
			continue
		}

		wd, err := os.Getwd()
		if err != nil {
			fmt.Println("could not get working directory:", err)
			return 1
		}
		if err := rec.Materialize(state, wd); err != nil {
			results = append(results, runResult{
				Run:         i,
				OK:          false,
				Mode:        "power-cut",
				Strategy:    strategy.String(),
				TraceSource: "recorded",
				CrashSeq:    uint64(cp.Seq),
				CrashSide:   sideString(cp.Side),
				Message:     err.Error(),
			})
			failed++
			if !opts.jsonOut {
				fmt.Printf("run %d: FAILED to materialize: %v\n", i, err)
			}
			os.Remove(tracePath)
			continue
		}

		checkParts := strings.Fields(opts.check)
		out, err := exec.Command(checkParts[0], checkParts[1:]...).Output()
		msg := strings.TrimSpace(string(out))

		if err == nil {
			results = append(results, runResult{
				Run:         i,
				OK:          true,
				Mode:        "power-cut",
				Strategy:    strategy.String(),
				TraceSource: "recorded",
				CrashSeq:    uint64(cp.Seq),
				CrashSide:   sideString(cp.Side),
			})
			if !opts.jsonOut && !opts.quiet {
				fmt.Printf("run %d: ok (crash at seq %d %s)\n", i, cp.Seq, sideString(cp.Side))
			}
		} else if _, ok := err.(*exec.ExitError); ok {
			failed++
			results = append(results, runResult{
				Run:         i,
				OK:          false,
				Mode:        "power-cut",
				Strategy:    strategy.String(),
				TraceSource: "recorded",
				CrashSeq:    uint64(cp.Seq),
				CrashSide:   sideString(cp.Side),
				Message:     msg,
			})
			if !opts.jsonOut {
				fmt.Printf("run %d: BROKEN (crash at seq %d %s): %s\n", i, cp.Seq, sideString(cp.Side), msg)
			}
			if err := keepBroken(opts.keepBrokenDir, opts.clean, i); err != nil {
				fmt.Fprintf(os.Stderr, "could not keep broken file for run %d: %v\n", i, err)
				os.Remove(tracePath)
				return 1
			}
		} else {
			fmt.Println("could not run checker:", err)
			os.Remove(tracePath)
			return 1
		}

		os.Remove(tracePath)
	}

	emitReport(opts, "power-cut", strategy.String(), failed, results)
	if failed > 0 {
		return 1
	}
	return 0
}

// emitReport prints the final report in human or JSON form.
func emitReport(opts powerCutOptions, mode, strategy string, failed int, results []runResult) {
	if opts.jsonOut {
		out, _ := json.MarshalIndent(report{
			Seed:     opts.seed,
			Runs:     opts.runs,
			Failed:   failed,
			Results:  results,
			Mode:     mode,
			Strategy: strategy,
		}, "", "  ")
		fmt.Println(string(out))
		return
	}
	fmt.Printf("\n%d of %d runs lost or broke data\n", failed, opts.runs)
	if failed > 0 {
		fmt.Printf("replay these exact crash points with: --seed %d\n", opts.seed)
	}
}

// sideString converts a CrashSide to its JSON-friendly form.
func sideString(s model.CrashSide) string {
	if s == model.CrashBefore {
		return "before"
	}
	return "after"
}
