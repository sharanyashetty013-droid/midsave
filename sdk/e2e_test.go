package sdk

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sharanyashetty013-droid/midsave/internal/crash"
	"github.com/sharanyashetty013-droid/midsave/internal/model"
	"github.com/sharanyashetty013-droid/midsave/internal/recovery"
)

func TestPowerCutPipelineEndToEnd(t *testing.T) {
	// 1. Record a trace.
	s := Start()
	s.Write("data.txt", 0, []byte("1\n"))
	s.Fsync("data.txt")
	s.Append("data.txt", []byte("2\n"))
	s.Fsync("data.txt")
	s.Append("data.txt", []byte("3\n"))
	s.Fsync("data.txt")
	tr, err := s.Trace()
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	s.Close()

	// 2. Select a crash point deterministically via the crash engine.
	engine := crash.NewEngine(crash.StrategyBarrier)
	cp, err := engine.Select(tr, 42)
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if cp.Seq < 1 || cp.Seq > 6 {
		t.Fatalf("unexpected crash point %+v", cp)
	}

	// 3. Recover.
	r := recovery.NewRecovery()
	state, err := r.Recover(tr, cp)
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}

	// 4. Materialize to a temp dir.
	dir := t.TempDir()
	if err := r.Materialize(state, dir); err != nil {
		t.Fatalf("Materialize: %v", err)
	}

	// 5. Read materialized file. Durable state at any crash point in this
	// trace is a prefix of "1\n2\n3\n". Assert the content is one of the
	// valid prefixes (or the file is absent if the crash was before the
	// first barrier).
	raw, err := os.ReadFile(filepath.Join(dir, "data.txt"))
	if os.IsNotExist(err) {
		return // crash before first barrier: no durable state — valid
	}
	if err != nil {
		t.Fatalf("read data.txt: %v", err)
	}
	content := string(raw)
	valid := map[string]bool{
		"":          true,
		"1\n":       true,
		"1\n2\n":    true,
		"1\n2\n3\n": true,
	}
	if !valid[content] {
		t.Fatalf("materialized data.txt is not a valid prefix: %q", content)
	}
}

func TestDeterministicPipelineAcrossRuns(t *testing.T) {
	// Run the entire record -> select -> recover -> materialize pipeline
	// twice and assert byte-identical materialized output.
	run := func() []byte {
		s := Start()
		s.Write("data.txt", 0, []byte("alpha"))
		s.Fsync("data.txt")
		s.Append("data.txt", []byte("beta"))
		s.Fsync("data.txt")
		tr, err := s.Trace()
		if err != nil {
			t.Fatalf("Trace: %v", err)
		}
		s.Close()

		cp := model.CrashPoint{Seq: 2, Side: model.CrashAfter}
		r := recovery.NewRecovery()
		state, err := r.Recover(tr, cp)
		if err != nil {
			t.Fatalf("Recover: %v", err)
		}
		dir := t.TempDir()
		if err := r.Materialize(state, dir); err != nil {
			t.Fatalf("Materialize: %v", err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, "data.txt"))
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		return raw
	}
	a, b := run(), run()
	if string(a) != string(b) {
		t.Fatalf("pipeline not deterministic:\n%q\n---\n%q", a, b)
	}
	if string(a) != "alpha" {
		t.Fatalf("materialized = %q, want alpha", a)
	}
}
