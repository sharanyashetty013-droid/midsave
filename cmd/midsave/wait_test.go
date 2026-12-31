package main

import (
	"os"
	"strings"
	"testing"
)

func TestBadWaitRangeIsRejected(t *testing.T) {
	out, err := runMidsave(t, "--app", "x", "--check", "x", "--min-wait", "1s", "--max-wait", "1s")
	if err == nil || !strings.Contains(out, "--max-wait must be") {
		t.Fatalf("expected a wait range error, got %v:\n%s", err, out)
	}
}

func TestShortWaitIsUsed(t *testing.T) {
	out, err := runMidsave(t,
		"--app", os.Args[0]+" helper-sleep",
		"--check", os.Args[0]+" helper-check-ok",
		"--runs", "1", "--min-wait", "5ms", "--max-wait", "6ms", "--json")
	if err != nil || !strings.Contains(out, `"killedAfterMs": 5`) {
		t.Fatalf("expected a kill after 5ms, got %v:\n%s", err, out)
	}
}
