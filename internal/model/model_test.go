package model

import (
	"bytes"
	"errors"
	"testing"
)

func TestOpKindString(t *testing.T) {
	cases := map[OpKind]string{
		OpWrite:    "write",
		OpAppend:   "append",
		OpTruncate: "truncate",
		OpRename:   "rename",
		OpFsync:    "fsync",
	}
	for k, want := range cases {
		if got := k.String(); got != want {
			t.Errorf("OpKind(%d).String() = %q, want %q", k, got, want)
		}
	}
}

func TestOperationIsBarrier(t *testing.T) {
	if (Operation{Kind: OpFsync}).IsBarrier() != true {
		t.Fatal("fsync should be a barrier")
	}
	for _, k := range []OpKind{OpWrite, OpAppend, OpTruncate, OpRename} {
		if (Operation{Kind: k}).IsBarrier() {
			t.Fatalf("%s should not be a barrier", k)
		}
	}
}

func TestApplyWriteAndAppend(t *testing.T) {
	s := NewState()
	s.Apply(Operation{Kind: OpWrite, Target: "a", Offset: 0, Payload: []byte("hello")})
	s.Apply(Operation{Kind: OpAppend, Target: "a", Payload: []byte(" world")})

	if got := string(s.Volatile()["a"]); got != "hello world" {
		t.Fatalf("volatile[a] = %q, want %q", got, "hello world")
	}
	if len(s.Durable()) != 0 {
		t.Fatalf("durable should be empty before barrier, got %v", s.Durable())
	}
}

func TestApplyTruncate(t *testing.T) {
	s := NewState()
	s.Apply(Operation{Kind: OpWrite, Target: "a", Payload: []byte("abcdef")})
	s.Apply(Operation{Kind: OpTruncate, Target: "a", Offset: 3})

	if got := string(s.Volatile()["a"]); got != "abc" {
		t.Fatalf("volatile[a] = %q, want %q", got, "abc")
	}
}

func TestApplyRename(t *testing.T) {
	s := NewState()
	s.Apply(Operation{Kind: OpWrite, Target: "tmp", Payload: []byte("data")})
	s.Apply(Operation{Kind: OpRename, Target: "tmp", Path: "final"})

	v := s.Volatile()
	if _, ok := v["tmp"]; ok {
		t.Fatal("tmp should be gone after rename")
	}
	if got := string(v["final"]); got != "data" {
		t.Fatalf("volatile[final] = %q, want %q", got, "data")
	}
}

func TestBarrierPromotesVolatileToDurable(t *testing.T) {
	s := NewState()
	s.Apply(Operation{Kind: OpWrite, Target: "a", Payload: []byte("v1")})
	s.Apply(Operation{Kind: OpFsync, Target: "a"})

	if got := string(s.Durable()["a"]); got != "v1" {
		t.Fatalf("durable[a] = %q, want %q", got, "v1")
	}

	// Subsequent volatile writes do not affect durable until next barrier.
	s.Apply(Operation{Kind: OpWrite, Target: "a", Payload: []byte("v2")})
	if got := string(s.Durable()["a"]); got != "v1" {
		t.Fatalf("durable[a] changed without barrier: %q", got)
	}
}

func TestGlobalBarrierPromotesAllTargets(t *testing.T) {
	s := NewState()
	s.Apply(Operation{Kind: OpWrite, Target: "a", Payload: []byte("1")})
	s.Apply(Operation{Kind: OpWrite, Target: "b", Payload: []byte("2")})
	s.Apply(Operation{Kind: OpFsync, Target: ""})

	d := s.Durable()
	if string(d["a"]) != "1" || string(d["b"]) != "2" {
		t.Fatalf("global barrier did not promote all targets: %v", d)
	}
}

func TestDiscardDropsVolatileKeepsDurable(t *testing.T) {
	s := NewState()
	s.Apply(Operation{Kind: OpWrite, Target: "a", Payload: []byte("durable")})
	s.Apply(Operation{Kind: OpFsync, Target: "a"})
	s.Apply(Operation{Kind: OpWrite, Target: "a", Payload: []byte("volatile")})

	s.Discard()

	if got := string(s.Volatile()["a"]); got != "" {
		t.Fatalf("volatile[a] should be empty after discard, got %q", got)
	}
	if got := string(s.Durable()["a"]); got != "durable" {
		t.Fatalf("durable[a] = %q, want %q", got, "durable")
	}
}

func TestRecoverReturnsDurableOnly(t *testing.T) {
	s := NewState()
	s.Apply(Operation{Kind: OpWrite, Target: "a", Payload: []byte("saved")})
	s.Apply(Operation{Kind: OpFsync, Target: "a"})
	s.Apply(Operation{Kind: OpWrite, Target: "a", Payload: []byte("unsaved")})

	r := s.Recover()
	if len(r.Volatile()) != 0 {
		t.Fatalf("recovered volatile should be empty, got %v", r.Volatile())
	}
	if got := string(r.Durable()["a"]); got != "saved" {
		t.Fatalf("recovered durable[a] = %q, want %q", got, "saved")
	}
}

func TestDeterminismIdenticalSequenceIdenticalState(t *testing.T) {
	ops := []Operation{
		{Kind: OpWrite, Target: "a", Payload: []byte("x")},
		{Kind: OpAppend, Target: "a", Payload: []byte("y")},
		{Kind: OpFsync, Target: "a"},
		{Kind: OpWrite, Target: "a", Payload: []byte("z")},
	}

	run := func() *State {
		s := NewState()
		for _, op := range ops {
			s.Apply(op)
		}
		return s
	}

	a, b := run(), run()
	if !bytes.Equal(a.Volatile()["a"], b.Volatile()["a"]) {
		t.Fatal("volatile state not deterministic across identical runs")
	}
	if !bytes.Equal(a.Durable()["a"], b.Durable()["a"]) {
		t.Fatal("durable state not deterministic across identical runs")
	}
}

func TestBarrierCompletenessInvariant(t *testing.T) {
	s := NewState()
	s.Apply(Operation{Kind: OpWrite, Target: "a", Payload: []byte("data")})
	s.Apply(Operation{Kind: OpFsync, Target: "a"})

	r := s.Recover()
	if err := BarrierCompleteness.Check(r); err != nil {
		t.Fatalf("invariant failed: %v", err)
	}

	// A recovered state with non-empty volatile must fail.
	bad := s.Recover()
	bad.volatile["a"] = []byte("leaked")
	if err := BarrierCompleteness.Check(bad); err == nil {
		t.Fatal("expected invariant to fail on non-empty volatile layer")
	} else {
		var invErr *ErrInvariantFailed
		if !errors.As(err, &invErr) {
			t.Fatalf("expected ErrInvariantFailed, got %T", err)
		}
		if invErr.Invariant != "barrier-completeness" {
			t.Fatalf("wrong invariant name: %q", invErr.Invariant)
		}
	}
}

func TestNewInvariantFunc(t *testing.T) {
	inv := NewInvariantFunc("always-ok", func(*State) error { return nil })
	if inv.Name() != "always-ok" {
		t.Fatalf("Name() = %q", inv.Name())
	}
	if err := inv.Check(NewState()); err != nil {
		t.Fatalf("Check() = %v, want nil", err)
	}
}
