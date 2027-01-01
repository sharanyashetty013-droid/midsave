package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// When MIDSAVE_RUN_MAIN is set, the test binary acts as the midsave CLI so
// tests can run it as a real process with its own arguments and exit code.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "helper-fast-exit":
			os.Exit(0)
		case "helper-sleep":
			time.Sleep(10 * time.Second)
			os.Exit(0)
		case "helper-rewrite-ok", "helper-rewrite-broken":
			if err := os.WriteFile("data.txt", []byte("checker changed this"), 0600); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			if os.Args[1] == "helper-rewrite-broken" {
				os.Exit(1)
			}
			os.Exit(0)
		case "helper-check-broken":
			fmt.Println("missing record")
			os.Exit(1)
		case "helper-check-ok":
			fmt.Println("OK")
			os.Exit(0)
		}
	}
	if os.Getenv("MIDSAVE_RUN_MAIN") == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runMidsave(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), "MIDSAVE_RUN_MAIN=1")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestVersionFlag(t *testing.T) {
	out, err := runMidsave(t, "--version")
	if err != nil {
		t.Fatalf("midsave --version failed: %v\n%s", err, out)
	}
	want := "midsave " + currentVersion() + "\n"
	if out != want {
		t.Fatalf("midsave --version printed %q, want %q", out, want)
	}
}

func TestCurrentVersionUsesBuildTimeValue(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })

	version = "0.1.0"
	if got := currentVersion(); got != "0.1.0" {
		t.Fatalf("currentVersion() = %q, want %q", got, "0.1.0")
	}
}

func TestMissingArgsStillShowsUsage(t *testing.T) {
	out, err := runMidsave(t)
	if err == nil {
		t.Fatalf("midsave with no args should fail, got success:\n%s", out)
	}
	if !strings.Contains(out, "usage: midsave") {
		t.Fatalf("expected usage message, got:\n%s", out)
	}
}

func TestAppFinishedBeforeKillText(t *testing.T) {
	out, err := runMidsave(
		t,
		"--app", os.Args[0]+" helper-fast-exit",
		"--check", os.Args[0]+" helper-check-ok",
		"--runs", "1",
		"--seed", "1",
	)
	if err == nil {
		t.Fatalf("expected non-zero exit when nothing was crash-tested:\n%s", out)
	}
	if !strings.Contains(out, "run 1: app finished before kill") {
		t.Fatalf("expected early-exit message, got:\n%s", out)
	}
	if !strings.Contains(out, "1 of 1 runs finished before kill") {
		t.Fatalf("expected early-exit summary, got:\n%s", out)
	}
}

func TestAppFinishedBeforeKillJSON(t *testing.T) {
	out, err := runMidsave(
		t,
		"--app", os.Args[0]+" helper-fast-exit",
		"--check", os.Args[0]+" helper-check-ok",
		"--runs", "1",
		"--seed", "1",
		"--json",
	)
	if err == nil {
		t.Fatalf("expected non-zero exit from --json:\n%s", out)
	}

	var got report
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json output: %v\n%s", err, out)
	}
	if got.FinishedEarly != 1 || got.Failed != 0 || len(got.Results) != 1 {
		t.Fatalf("unexpected report: %+v", got)
	}
	r := got.Results[0]
	if r.OK || !r.FinishedEarly || r.KilledAfterMs != 0 || r.Message != "app finished before kill" {
		t.Fatalf("unexpected run result: %+v", r)
	}
}

func TestAppKilledReportsOK(t *testing.T) {
	out, err := runMidsave(
		t,
		"--app", os.Args[0]+" helper-sleep",
		"--check", os.Args[0]+" helper-check-ok",
		"--runs", "1",
		"--seed", "1",
	)
	if err != nil {
		t.Fatalf("midsave failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "run 1: ok") {
		t.Fatalf("expected run 1: ok, got:\n%s", out)
	}
}

func TestQuietKeepsSummaryAndFailures(t *testing.T) {
	for _, mode := range []string{"kill", "power-cut"} {
		for _, broken := range []bool{false, true} {
			check := "helper-check-ok"
			if broken {
				check = "helper-check-broken"
			}
			args := []string{"--quiet", "--mode", mode, "--runs", "1", "--seed", "1", "--app", os.Args[0] + " helper-sleep", "--check", os.Args[0] + " " + check}
			if mode == "power-cut" {
				args = append(args, "--trace", writeFixtureTrace(t))
			}
			out, err := runMidsave(t, args...)
			if (err != nil) != broken || !strings.Contains(out, "of 1 runs lost or broke data") || strings.Contains(out, "seed:") || strings.Contains(out, "run 1: ok") {
				t.Fatalf("%s quiet output (broken=%t): %v\n%s", mode, broken, err, out)
			}
			if broken && (!strings.Contains(out, "BROKEN") || !strings.Contains(out, "missing record")) {
				t.Fatalf("missing checker details: %s", out)
			}
		}
	}
}
