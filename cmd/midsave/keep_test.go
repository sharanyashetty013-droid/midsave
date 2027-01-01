package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestKeepBrokenCopiesEachRun(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "broken")
	clean := filepath.Join(t.TempDir(), "data.bin")
	contents := [][]byte{{0, 0xff, 'a', '\n'}, {2, 0, 'b'}}
	for i, data := range contents {
		if err := os.WriteFile(clean, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := keepBroken(dir, clean, i+1); err != nil {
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

func TestKeepBrokenEmptyDirectoryIsNoop(t *testing.T) {
	if err := keepBroken("", filepath.Join(t.TempDir(), "missing"), 1); err != nil {
		t.Fatalf("empty destination must not require a source: %v", err)
	}
}

func TestKeepBrokenRejectsMissingOrNonregularSource(t *testing.T) {
	for _, clean := range []string{filepath.Join(t.TempDir(), "missing"), t.TempDir()} {
		dir := filepath.Join(t.TempDir(), "broken")
		if err := keepBroken(dir, clean, 1); err == nil {
			t.Fatalf("keepBroken unexpectedly accepted %q", clean)
		}
		if _, err := os.Stat(filepath.Join(dir, "run-1")); !os.IsNotExist(err) {
			t.Fatalf("invalid source left a destination: %v", err)
		}
	}
}

func TestKeepBrokenDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	clean := filepath.Join(t.TempDir(), "data.txt")
	dest := filepath.Join(dir, "run-1")
	if err := os.WriteFile(clean, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := keepBroken(dir, clean, 1); err == nil {
		t.Fatal("keepBroken unexpectedly overwrote an existing run")
	}
	for name, want := range map[string]string{clean: "new", dest: "old"} {
		got, err := os.ReadFile(name)
		if err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v; want %q", name, got, err, want)
		}
	}
}
