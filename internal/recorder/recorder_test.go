package recorder

import (
	"bytes"
	"testing"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
)

func TestEmptyRecorderTraceIsAnError(t *testing.T) {
	r := NewRecorder()
	if _, err := r.Trace(); err == nil {
		t.Fatal("expected error for empty recorder")
	}
}

func TestSeqStartsAtOneAndIncrements(t *testing.T) {
	r := NewRecorder()
	if got := r.EmitWrite("a", 0, []byte("x")); got != 1 {
		t.Fatalf("first seq = %d, want 1", got)
	}
	if got := r.EmitFsync("a"); got != 2 {
		t.Fatalf("second seq = %d, want 2", got)
	}
	if got := r.EmitAppend("a", []byte("y")); got != 3 {
		t.Fatalf("third seq = %d, want 3", got)
	}
	if r.Len() != 3 {
		t.Fatalf("Len() = %d, want 3", r.Len())
	}
}

func TestOrderIsCallOrder(t *testing.T) {
	r := NewRecorder()
	r.EmitWrite("a", 0, []byte("1"))
	r.EmitFsync("a")
	r.EmitAppend("a", []byte("2"))
	r.EmitFsync("a")

	tr, err := r.Trace()
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	want := []model.OpKind{model.OpWrite, model.OpFsync, model.OpAppend, model.OpFsync}
	for i, k := range want {
		if tr.Operations[i].Kind != k {
			t.Fatalf("op %d kind = %v, want %v", i+1, tr.Operations[i].Kind, k)
		}
	}
}

func TestPayloadIsCopiedOnInput(t *testing.T) {
	r := NewRecorder()
	buf := []byte("original")
	r.EmitAppend("a", buf)
	copy(buf, []byte("MUTATED!"))

	tr, err := r.Trace()
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if got := string(tr.Operations[0].Payload); got != "original" {
		t.Fatalf("payload = %q, want %q (recorder must copy on input)", got, "original")
	}
}

func TestAllEmitMethodsProduceExpectedOps(t *testing.T) {
	r := NewRecorder()
	r.EmitWrite("a", 5, []byte("w"))
	r.EmitAppend("a", []byte("p"))
	r.EmitTruncate("a", 3)
	r.EmitRename("a", "b")
	r.EmitFsync("b")

	tr, err := r.Trace()
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if len(tr.Operations) != 5 {
		t.Fatalf("ops = %d, want 5", len(tr.Operations))
	}
	checks := []struct {
		i      int
		kind   model.OpKind
		target string
		offset int64
		path   string
	}{
		{0, model.OpWrite, "a", 5, ""},
		{1, model.OpAppend, "a", 0, ""},
		{2, model.OpTruncate, "a", 3, ""},
		{3, model.OpRename, "a", 0, "b"},
		{4, model.OpFsync, "b", 0, ""},
	}
	for _, c := range checks {
		op := tr.Operations[c.i]
		if op.Kind != c.kind || op.Target != c.target || op.Offset != c.offset || op.Path != c.path {
			t.Fatalf("op %d = %+v, want kind=%v target=%q offset=%d path=%q",
				c.i+1, op, c.kind, c.target, c.offset, c.path)
		}
	}
}

func TestTraceIsValidAndVersioned(t *testing.T) {
	r := NewRecorder()
	r.EmitWrite("a", 0, []byte("x"))
	r.EmitFsync("a")

	tr, err := r.Trace()
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if tr.Version != 1 {
		t.Fatalf("version = %d, want 1", tr.Version)
	}
	// Already validated inside Trace(); re-validate as defense in depth.
	if err := tr.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestDeterministicAcrossTwoRecorders(t *testing.T) {
	record := func() []byte {
		r := NewRecorder()
		r.EmitWrite("a", 0, []byte("hello"))
		r.EmitAppend("a", []byte(" world"))
		r.EmitFsync("a")
		tr, err := r.Trace()
		if err != nil {
			t.Fatalf("Trace: %v", err)
		}
		raw, err := tr.Marshal()
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		return raw
	}

	a, b := record(), record()
	if !bytes.Equal(a, b) {
		t.Fatalf("two identical recordings produced different traces:\n%s\n---\n%s", a, b)
	}
}
