package storage

import (
	"bytes"
	"testing"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
)

func ops() []model.Operation {
	return []model.Operation{
		{Seq: 1, Kind: model.OpWrite, Target: "a", Offset: 0, Payload: []byte("hello")},
		{Seq: 2, Kind: model.OpFsync, Target: "a"},
		{Seq: 3, Kind: model.OpAppend, Target: "a", Payload: []byte(" world")},
		{Seq: 4, Kind: model.OpFsync, Target: "a"},
		{Seq: 5, Kind: model.OpWrite, Target: "a", Offset: 0, Payload: []byte("bye")},
	}
}

func TestApplyCrashBeforeFirstBarrier(t *testing.T) {
	m := NewStorageModel()
	r, err := m.ApplyUntil(ops(), model.CrashPoint{Seq: 2, Side: model.CrashBefore})
	if err != nil {
		t.Fatalf("ApplyUntil: %v", err)
	}
	if len(r.Volatile()) != 0 {
		t.Fatalf("recovered volatile should be empty, got %v", r.Volatile())
	}
	if _, ok := r.Durable()["a"]; ok {
		t.Fatalf("durable[a] should be absent (no barrier completed): %q", r.Durable()["a"])
	}
}

func TestApplyCrashAfterFirstBarrier(t *testing.T) {
	m := NewStorageModel()
	r, err := m.ApplyUntil(ops(), model.CrashPoint{Seq: 2, Side: model.CrashAfter})
	if err != nil {
		t.Fatalf("ApplyUntil: %v", err)
	}
	if got := string(r.Durable()["a"]); got != "hello" {
		t.Fatalf("durable[a] = %q, want %q", got, "hello")
	}
}

func TestApplyCrashBeforeSecondBarrier(t *testing.T) {
	m := NewStorageModel()
	r, err := m.ApplyUntil(ops(), model.CrashPoint{Seq: 4, Side: model.CrashBefore})
	if err != nil {
		t.Fatalf("ApplyUntil: %v", err)
	}
	if got := string(r.Durable()["a"]); got != "hello" {
		t.Fatalf("durable[a] = %q, want %q (barrier 2 never completed)", got, "hello")
	}
}

func TestApplyCrashAfterSecondBarrier(t *testing.T) {
	m := NewStorageModel()
	r, err := m.ApplyUntil(ops(), model.CrashPoint{Seq: 4, Side: model.CrashAfter})
	if err != nil {
		t.Fatalf("ApplyUntil: %v", err)
	}
	if got := string(r.Durable()["a"]); got != "hello world" {
		t.Fatalf("durable[a] = %q, want %q", got, "hello world")
	}
}

func TestApplyCrashAfterUnbarrieredWrite(t *testing.T) {
	m := NewStorageModel()
	r, err := m.ApplyUntil(ops(), model.CrashPoint{Seq: 5, Side: model.CrashAfter})
	if err != nil {
		t.Fatalf("ApplyUntil: %v", err)
	}
	// Op 5 overwrites "hello world" with "bye" but never fsyncs, so durable
	// state remains "hello world".
	if got := string(r.Durable()["a"]); got != "hello world" {
		t.Fatalf("durable[a] = %q, want %q (unbarriered write must not survive)", got, "hello world")
	}
}

func TestCrashPointNotFound(t *testing.T) {
	m := NewStorageModel()
	if _, err := m.ApplyUntil(ops(), model.CrashPoint{Seq: 99, Side: model.CrashBefore}); err == nil {
		t.Fatal("expected error for missing crash point")
	}
}

func TestDeterminismIdenticalInputsIdenticalRecoveredState(t *testing.T) {
	run := func() *model.State {
		m := NewStorageModel()
		r, err := m.ApplyUntil(ops(), model.CrashPoint{Seq: 3, Side: model.CrashAfter})
		if err != nil {
			t.Fatalf("ApplyUntil: %v", err)
		}
		return r
	}
	a, b := run(), run()
	if !bytes.Equal(a.Durable()["a"], b.Durable()["a"]) {
		t.Fatalf("recovered state not deterministic:\n%q\n---\n%q", a.Durable()["a"], b.Durable()["a"])
	}
}

func TestApplyRejectsEmptyTarget(t *testing.T) {
	m := NewStorageModel()
	err := m.Apply(model.Operation{Seq: 1, Kind: model.OpFsync, Target: ""})
	if err == nil {
		t.Fatal("expected error for empty target")
	}
}
