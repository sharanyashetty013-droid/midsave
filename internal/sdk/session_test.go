package sdk

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
)

func TestStartReturnsEmptySession(t *testing.T) {
	s := Start()
	defer s.Close()
	if s.Len() != 0 {
		t.Fatalf("Len() = %d, want 0", s.Len())
	}
}

func TestEmitReturnsIncrementingSeq(t *testing.T) {
	s := Start()
	defer s.Close()
	if got := s.Write("a", 0, []byte("x")); got != 1 {
		t.Fatalf("Write seq = %d, want 1", got)
	}
	if got := s.Fsync("a"); got != 2 {
		t.Fatalf("Fsync seq = %d, want 2", got)
	}
	if s.Len() != 2 {
		t.Fatalf("Len() = %d, want 2", s.Len())
	}
}

func TestNilSessionIsSafe(t *testing.T) {
	var s *Session
	if got := s.Write("a", 0, []byte("x")); got != 0 {
		t.Fatalf("nil Write seq = %d, want 0", got)
	}
	if got := s.Append("a", []byte("x")); got != 0 {
		t.Fatalf("nil Append seq = %d, want 0", got)
	}
	if got := s.Truncate("a", 0); got != 0 {
		t.Fatalf("nil Truncate seq = %d, want 0", got)
	}
	if got := s.Rename("a", "b"); got != 0 {
		t.Fatalf("nil Rename seq = %d, want 0", got)
	}
	if got := s.Fsync("a"); got != 0 {
		t.Fatalf("nil Fsync seq = %d, want 0", got)
	}
	if s.Len() != 0 {
		t.Fatalf("nil Len() = %d, want 0", s.Len())
	}
	if err := s.Close(); err != nil {
		t.Fatalf("nil Close() = %v, want nil", err)
	}
	if _, err := s.Trace(); err == nil {
		t.Fatal("nil Trace() should error")
	}
}

func TestClosedSessionIsNoOp(t *testing.T) {
	s := Start()
	s.Write("a", 0, []byte("x"))
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got := s.Write("a", 0, []byte("y")); got != 0 {
		t.Fatalf("Write after Close = %d, want 0", got)
	}
	if s.Len() != 0 {
		t.Fatalf("Len() after Close = %d, want 0", s.Len())
	}
	if _, err := s.Trace(); err == nil {
		t.Fatal("Trace() after Close should error")
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	s := Start()
	if err := s.Close(); err != nil {
		t.Fatalf("Close #1: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close #2: %v", err)
	}
}

func TestTraceReturnsValidTrace(t *testing.T) {
	s := Start()
	defer s.Close()
	s.Write("data.txt", 0, []byte("hello"))
	s.Fsync("data.txt")
	tr, err := s.Trace()
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if tr.Version != 1 {
		t.Fatalf("version = %d, want 1", tr.Version)
	}
	if len(tr.Operations) != 2 {
		t.Fatalf("ops = %d, want 2", len(tr.Operations))
	}
	if tr.Operations[1].Kind != model.OpFsync {
		t.Fatalf("op2 kind = %v, want fsync", tr.Operations[1].Kind)
	}
}

func TestTraceEmptySessionErrors(t *testing.T) {
	s := Start()
	defer s.Close()
	if _, err := s.Trace(); err == nil {
		t.Fatal("Trace() on empty session should error")
	}
}

func TestSaveWritesJSON(t *testing.T) {
	s := Start()
	defer s.Close()
	s.Write("a.txt", 0, []byte("hi"))
	s.Fsync("a.txt")

	dir := t.TempDir()
	path := filepath.Join(dir, "trace.json")
	if err := s.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved trace: %v", err)
	}
	// Validate it parses as JSON with the expected fields.
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatalf("saved trace is not valid JSON: %v", err)
	}
	if v, _ := generic["version"].(float64); int(v) != 1 {
		t.Fatalf("saved version = %v, want 1", generic["version"])
	}
	ops, ok := generic["operations"].([]any)
	if !ok || len(ops) != 2 {
		t.Fatalf("saved operations = %v, want 2 entries", generic["operations"])
	}
	// Payload should be base64 on the wire.
	op0 := ops[0].(map[string]any)
	if op0["payload"] != "aGk=" { // base64("hi")
		t.Fatalf("saved payload = %v, want aGk=", op0["payload"])
	}
}

func TestDeterminismAcrossSessions(t *testing.T) {
	record := func() []byte {
		s := Start()
		defer s.Close()
		s.Write("data.txt", 0, []byte("hello"))
		s.Append("data.txt", []byte(" world"))
		s.Fsync("data.txt")
		tr, err := s.Trace()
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
		t.Fatalf("identical instrumentation produced different traces:\n%s\n---\n%s", a, b)
	}
}

func TestSinkRecord(t *testing.T) {
	s := Start()
	defer s.Close()
	ops := []model.Operation{
		{Kind: model.OpWrite, Target: "a", Offset: 0, Payload: []byte("x")},
		{Kind: model.OpAppend, Target: "a", Payload: []byte("y")},
		{Kind: model.OpTruncate, Target: "a", Offset: 1},
		{Kind: model.OpRename, Target: "a", Path: "b"},
		{Kind: model.OpFsync, Target: "b"},
	}
	for _, op := range ops {
		if err := s.Record(op); err != nil {
			t.Fatalf("Record(%v): %v", op.Kind, err)
		}
	}
	tr, err := s.Trace()
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if len(tr.Operations) != 5 {
		t.Fatalf("ops = %d, want 5", len(tr.Operations))
	}
}
