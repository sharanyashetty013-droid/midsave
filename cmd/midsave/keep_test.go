package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCopySnapshotCopiesEachRun(t *testing.T) {
	dir := t.TempDir()
	clean := filepath.Join(t.TempDir(), "data.bin")
	contents := [][]byte{{0, 0xff, 'a', '\n'}, {2, 0, 'b'}}
	for i, data := range contents {
		if err := os.WriteFile(clean, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := copySnapshot(clean, filepath.Join(dir, fmt.Sprintf("run-%d", i+1))); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(clean)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("source for run %d: got %v, %v; want %v", i+1, got, err, data)
		}
	}
	for i, want := range contents {
		got, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("run-%d", i+1)))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("snapshot for run %d: got %v, %v; want %v", i+1, got, err, want)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != len(contents) {
		t.Fatalf("snapshots: got %v, %v; want exactly %d files", entries, err, len(contents))
	}
}

func TestCopySnapshotRejectsMissingOrNonregularSource(t *testing.T) {
	for _, clean := range []string{filepath.Join(t.TempDir(), "missing"), t.TempDir()} {
		dir := t.TempDir()
		if err := copySnapshot(clean, filepath.Join(dir, "run-1")); err == nil {
			t.Fatalf("copySnapshot unexpectedly accepted %q", clean)
		}
		if _, err := os.Stat(filepath.Join(dir, "run-1")); !os.IsNotExist(err) {
			t.Fatalf("invalid source left a destination: %v", err)
		}
	}
}

func TestCopySnapshotDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	clean := filepath.Join(t.TempDir(), "data.txt")
	dest := filepath.Join(dir, "run-1")
	if err := os.WriteFile(clean, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := copySnapshot(clean, dest); err == nil {
		t.Fatal("copySnapshot unexpectedly overwrote an existing run")
	}
	for name, want := range map[string]string{clean: "new", dest: "old"} {
		got, err := os.ReadFile(name)
		if err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v; want %q", name, got, err, want)
		}
	}
}

func TestKeepBrokenPreservesPreCheckDataAcrossSessions(t *testing.T) {
	t.Chdir(t.TempDir())
	trace := writeFixtureTrace(t)
	for _, verdict := range []string{"ok", "broken", "broken"} {
		out, err := runMidsave(t,
			"--mode", "power-cut", "--trace", trace, "--clean", "data.txt",
			"--check", os.Args[0]+" helper-rewrite-"+verdict,
			"--keep-broken", "evidence", "--runs", "1", "--seed", "2",
		)
		if (err != nil) != (verdict == "broken") {
			t.Fatalf("checker %s: %v\n%s", verdict, err, out)
		}
		got, err := os.ReadFile("data.txt")
		if err != nil || string(got) != "checker changed this" {
			t.Fatalf("checker did not rewrite the source: %q, %v", got, err)
		}
		matches, err := filepath.Glob(filepath.Join("evidence", "*", "run-1"))
		if err != nil || (verdict == "ok" && len(matches) != 0) {
			t.Fatalf("unexpected snapshots after %s: %v, %v", verdict, matches, err)
		}
	}

	files, err := filepath.Glob(filepath.Join("evidence", "*", "run-1"))
	if err != nil || len(files) != 2 {
		t.Fatalf("wanted two separate broken sessions: %v, %v", files, err)
	}
	for _, file := range files {
		session := filepath.Base(filepath.Dir(file))
		stamp, _, _ := strings.Cut(session, "-")
		if _, err := time.Parse("20060102T150405Z", stamp); err != nil {
			t.Fatalf("session %q does not start with a UTC timestamp: %v", session, err)
		}
		got, err := os.ReadFile(file)
		if err != nil || string(got) != "ok\n" {
			t.Fatalf("pre-check snapshot %s: %q, %v", file, got, err)
		}
	}
}

func TestKeepBrokenMissingFileStillCountsBrokenRuns(t *testing.T) {
	t.Chdir(t.TempDir())
	cmd := exec.Command(os.Args[0],
		"--app", os.Args[0]+" helper-sleep", "--check", os.Args[0]+" helper-rewrite-broken",
		"--clean", "data.txt", "--keep-broken", "evidence", "--runs", "2",
		"--min-wait", "10ms", "--max-wait", "11ms", "--seed", "1", "--json",
	)
	cmd.Env = append(os.Environ(), "MIDSAVE_RUN_MAIN=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
		t.Fatalf("expected exit 1 for broken runs, got %v; stderr: %s", err, &stderr)
	}
	var got report
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("invalid JSON report: %v\n%s", err, out)
	}
	if got.Failed != 2 || len(got.Results) != 2 {
		t.Fatalf("expected both broken runs to be reported: %+v", got)
	}
	for _, r := range got.Results {
		if r.OK || r.FinishedEarly {
			t.Fatalf("expected a broken run: %+v", r)
		}
		if !strings.Contains(stderr.String(), fmt.Sprintf("warning: run %d: no file to keep", r.Run)) {
			t.Fatalf("missing warning for run %d: %s", r.Run, &stderr)
		}
	}
	if data, err := os.ReadFile("data.txt"); err != nil || string(data) != "checker changed this" {
		t.Fatalf("expected the checker-created file, got %q, %v", data, err)
	}
	if files, err := filepath.Glob(filepath.Join("evidence", "*", "run-*")); err != nil || len(files) != 0 {
		t.Fatalf("unexpected snapshots of checker-created data: %v, %v", files, err)
	}
}
