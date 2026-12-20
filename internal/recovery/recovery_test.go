package recovery

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
	"github.com/sharanyashetty013-droid/midsave/internal/trace"
)

func sampleTrace() *trace.Trace {
	tr := trace.New()
	tr.Operations = []model.Operation{
		{Seq: 1, Kind: model.OpWrite, Target: "data.txt", Offset: 0, Payload: []byte("hello")},
		{Seq: 2, Kind: model.OpFsync, Target: "data.txt"},
		{Seq: 3, Kind: model.OpAppend, Target: "data.txt", Payload: []byte(" world")},
		{Seq: 4, Kind: model.OpFsync, Target: "data.txt"},
	}
	return tr
}

func TestRecoverAfterFirstBarrier(t *testing.T) {
	r := NewRecovery()
	state, err := r.Recover(sampleTrace(), model.CrashPoint{Seq: 2, Side: model.CrashAfter})
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if got := string(state.Durable()["data.txt"]); got != "hello" {
		t.Fatalf("durable[data.txt] = %q, want %q", got, "hello")
	}
}

func TestRecoverDeterminism(t *testing.T) {
	r := NewRecovery()
	tr := sampleTrace()
	cp := model.CrashPoint{Seq: 3, Side: model.CrashAfter}
	a, err := r.Recover(tr, cp)
	if err != nil {
		t.Fatalf("Recover #1: %v", err)
	}
	b, err := r.Recover(tr, cp)
	if err != nil {
		t.Fatalf("Recover #2: %v", err)
	}
	if !bytes.Equal(a.Durable()["data.txt"], b.Durable()["data.txt"]) {
		t.Fatalf("recovered state not deterministic: %q vs %q",
			a.Durable()["data.txt"], b.Durable()["data.txt"])
	}
}

func TestRecoverMissingCrashPoint(t *testing.T) {
	r := NewRecovery()
	if _, err := r.Recover(sampleTrace(), model.CrashPoint{Seq: 99, Side: model.CrashBefore}); err == nil {
		t.Fatal("expected error for missing crash point")
	}
}

func TestMaterializeWritesDurableOnly(t *testing.T) {
	r := NewRecovery()
	state, err := r.Recover(sampleTrace(), model.CrashPoint{Seq: 3, Side: model.CrashAfter})
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	dir := t.TempDir()
	if err := r.Materialize(state, dir); err != nil {
		t.Fatalf("Materialize: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "data.txt"))
	if err != nil {
		t.Fatalf("read materialized: %v", err)
	}
	// Op 3 appended " world" to volatile but no barrier followed, so durable
	// remains "hello".
	if string(got) != "hello" {
		t.Fatalf("materialized data.txt = %q, want %q", got, "hello")
	}
}

func TestMaterializeAfterSecondBarrier(t *testing.T) {
	r := NewRecovery()
	state, err := r.Recover(sampleTrace(), model.CrashPoint{Seq: 4, Side: model.CrashAfter})
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	dir := t.TempDir()
	if err := r.Materialize(state, dir); err != nil {
		t.Fatalf("Materialize: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "data.txt"))
	if err != nil {
		t.Fatalf("read materialized: %v", err)
	}
	if string(got) != "hello world" {
		t.Fatalf("materialized data.txt = %q, want %q", got, "hello world")
	}
}

func TestMaterializeEmptyStateWritesNothing(t *testing.T) {
	r := NewRecovery()
	state, err := r.Recover(sampleTrace(), model.CrashPoint{Seq: 2, Side: model.CrashBefore})
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	dir := t.TempDir()
	if err := r.Materialize(state, dir); err != nil {
		t.Fatalf("Materialize: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("empty state materialized %d files, want 0", len(entries))
	}
}

func TestMaterializeNoTempFilesLeft(t *testing.T) {
	r := NewRecovery()
	state, err := r.Recover(sampleTrace(), model.CrashPoint{Seq: 2, Side: model.CrashAfter})
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	dir := t.TempDir()
	if err := r.Materialize(state, dir); err != nil {
		t.Fatalf("Materialize: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if len(e.Name()) >= 13 && e.Name()[:13] == ".midsave-tmp-" {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}

func TestMaterializeNestedTargetPath(t *testing.T) {
	tr := trace.New()
	tr.Operations = []model.Operation{
		{Seq: 1, Kind: model.OpWrite, Target: "sub/dir/data.txt", Offset: 0, Payload: []byte("nested")},
		{Seq: 2, Kind: model.OpFsync, Target: "sub/dir/data.txt"},
	}
	r := NewRecovery()
	state, err := r.Recover(tr, model.CrashPoint{Seq: 2, Side: model.CrashAfter})
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	dir := t.TempDir()
	if err := r.Materialize(state, dir); err != nil {
		t.Fatalf("Materialize: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "sub", "dir", "data.txt"))
	if err != nil {
		t.Fatalf("read nested materialized: %v", err)
	}
	if string(got) != "nested" {
		t.Fatalf("nested file = %q, want %q", got, "nested")
	}
}

func TestRecoverNilTrace(t *testing.T) {
	r := NewRecovery()
	if _, err := r.Recover(nil, model.CrashPoint{Seq: 1, Side: model.CrashBefore}); err == nil {
		t.Fatal("expected error for nil trace")
	}
}

func TestMaterializeNilState(t *testing.T) {
	r := NewRecovery()
	if err := r.Materialize(nil, t.TempDir()); err == nil {
		t.Fatal("expected error for nil state")
	}
}
