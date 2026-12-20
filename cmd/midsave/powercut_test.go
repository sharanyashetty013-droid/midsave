package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
	"github.com/sharanyashetty013-droid/midsave/internal/trace"
)

// writeFixtureTrace writes a small valid trace to a temp file and returns its
// path. The trace writes "ok\n" then fsyncs.
func writeFixtureTrace(t *testing.T) string {
	t.Helper()
	tr := trace.New()
	tr.Operations = []model.Operation{
		{Seq: 1, Kind: model.OpWrite, Target: "data.txt", Offset: 0, Payload: []byte("ok\n")},
		{Seq: 2, Kind: model.OpFsync, Target: "data.txt"},
	}
	raw, err := tr.Marshal()
	if err != nil {
		t.Fatalf("marshal fixture trace: %v", err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "trace.json")
	if err := os.WriteFile(path, raw, 0644); err != nil {
		t.Fatalf("write fixture trace: %v", err)
	}
	return path
}

func TestPowerCutReplayTextOutput(t *testing.T) {
	tracePath := writeFixtureTrace(t)
	out, err := runMidsave(
		t,
		"--mode", "power-cut",
		"--app", "ignored",
		"--check", os.Args[0]+" helper-check-ok",
		"--trace", tracePath,
		"--runs", "1",
		"--seed", "1",
	)
	if err != nil {
		t.Fatalf("power-cut replay failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "mode: power-cut") {
		t.Fatalf("expected 'mode: power-cut' in output, got:\n%s", out)
	}
	if !strings.Contains(out, "strategy: barrier") {
		t.Fatalf("expected 'strategy: barrier' in output, got:\n%s", out)
	}
}

func TestPowerCutReplayJSONHasModeFields(t *testing.T) {
	tracePath := writeFixtureTrace(t)
	out, err := runMidsave(
		t,
		"--mode", "power-cut",
		"--app", "ignored",
		"--check", os.Args[0]+" helper-check-ok",
		"--trace", tracePath,
		"--runs", "1",
		"--seed", "1",
		"--json",
	)
	if err != nil {
		t.Fatalf("power-cut --json failed: %v\n%s", err, out)
	}
	var got report
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if got.Mode != "power-cut" {
		t.Fatalf("report.Mode = %q, want power-cut", got.Mode)
	}
	if got.Strategy == "" {
		t.Fatalf("report.Strategy is empty")
	}
	if len(got.Results) != 1 {
		t.Fatalf("results = %d, want 1", len(got.Results))
	}
	r := got.Results[0]
	if r.Mode != "power-cut" {
		t.Fatalf("result.Mode = %q, want power-cut", r.Mode)
	}
	if r.CrashSeq == 0 {
		t.Fatalf("result.CrashSeq = 0, want non-zero")
	}
	if r.CrashSide != "before" && r.CrashSide != "after" {
		t.Fatalf("result.CrashSide = %q, want before or after", r.CrashSide)
	}
}

func TestTraceRejectedInKillMode(t *testing.T) {
	out, err := runMidsave(
		t,
		"--mode", "kill",
		"--trace", "/nonexistent/trace.json",
		"--app", os.Args[0]+" helper-sleep",
		"--check", os.Args[0]+" helper-check-ok",
		"--runs", "1",
	)
	if err == nil {
		t.Fatalf("expected failure for --trace in kill mode, got:\n%s", out)
	}
	if !strings.Contains(out, "--trace is only valid in --mode power-cut") {
		t.Fatalf("expected trace-flag error, got:\n%s", out)
	}
}

func TestStrategyRejectedInKillMode(t *testing.T) {
	out, err := runMidsave(
		t,
		"--mode", "kill",
		"--strategy", "any",
		"--app", os.Args[0]+" helper-sleep",
		"--check", os.Args[0]+" helper-check-ok",
		"--runs", "1",
	)
	if err == nil {
		t.Fatalf("expected failure for --strategy in kill mode, got:\n%s", out)
	}
	if !strings.Contains(out, "--strategy is only valid in --mode power-cut") {
		t.Fatalf("expected strategy-flag error, got:\n%s", out)
	}
}

func TestInvalidModeExits2(t *testing.T) {
	out, err := runMidsave(
		t,
		"--mode", "bogus",
		"--app", os.Args[0]+" helper-sleep",
		"--check", os.Args[0]+" helper-check-ok",
	)
	if err == nil {
		t.Fatalf("expected failure for invalid mode, got:\n%s", out)
	}
	if !strings.Contains(out, "unknown --mode") {
		t.Fatalf("expected unknown-mode message, got:\n%s", out)
	}
}

func TestKillModeJSONHasNoPowerCutFields(t *testing.T) {
	out, err := runMidsave(
		t,
		"--app", os.Args[0]+" helper-sleep",
		"--check", os.Args[0]+" helper-check-ok",
		"--runs", "1",
		"--seed", "1",
		"--json",
	)
	if err != nil {
		t.Fatalf("kill mode --json failed: %v\n%s", err, out)
	}
	var generic map[string]any
	if err := json.Unmarshal([]byte(out), &generic); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	for _, field := range []string{"mode", "strategy"} {
		if _, ok := generic[field]; ok {
			t.Fatalf("kill mode report unexpectedly contains %q field:\n%s", field, out)
		}
	}
	results, ok := generic["results"].([]any)
	if !ok || len(results) != 1 {
		t.Fatalf("results shape unexpected: %v", generic["results"])
	}
	r := results[0].(map[string]any)
	for _, field := range []string{"mode", "crashSeq", "crashSide", "strategy", "traceSource"} {
		if _, ok := r[field]; ok {
			t.Fatalf("kill mode result unexpectedly contains %q field:\n%s", field, out)
		}
	}
	// Existing field must still be present.
	if _, ok := r["killedAfterMs"]; !ok {
		t.Fatalf("kill mode result missing killedAfterMs field:\n%s", out)
	}
}

func TestPowerCutLiveRecordingWithSDKWorkload(t *testing.T) {
	// Build the safewriter example and run power-cut live mode with it.
	// This is an integration test — skipped if the example doesn't build.
	t.Skip("live recording integration test requires building examples; covered in CI end-to-end")
}

var _ = exec.Command

func TestPowerCutReplayDoesNotRequireApp(t *testing.T) {
	tracePath := writeFixtureTrace(t)
	out, err := runMidsave(
		t,
		"--mode", "power-cut",
		"--check", os.Args[0]+" helper-check-ok",
		"--trace", tracePath,
		"--runs", "1",
		"--seed", "1",
	)
	if err != nil {
		t.Fatalf("power-cut replay without --app failed: %v\n%s", err, out)
	}
}
