package crash

import (
	"testing"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
	"github.com/sharanyashetty013-droid/midsave/internal/trace"
)

func sampleTrace() *trace.Trace {
	tr := trace.New()
	tr.Operations = []model.Operation{
		{Seq: 1, Kind: model.OpWrite, Target: "a", Offset: 0, Payload: []byte("x")},
		{Seq: 2, Kind: model.OpFsync, Target: "a"},
		{Seq: 3, Kind: model.OpAppend, Target: "a", Payload: []byte("y")},
		{Seq: 4, Kind: model.OpFsync, Target: "a"},
		{Seq: 5, Kind: model.OpWrite, Target: "a", Offset: 0, Payload: []byte("z")},
	}
	return tr
}

func TestSelectDeterministicSameSeed(t *testing.T) {
	e := NewEngine(StrategyAny)
	tr := sampleTrace()
	a, err := e.Select(tr, 42)
	if err != nil {
		t.Fatalf("Select #1: %v", err)
	}
	b, err := e.Select(tr, 42)
	if err != nil {
		t.Fatalf("Select #2: %v", err)
	}
	if a != b {
		t.Fatalf("same seed produced different crash points: %+v vs %+v", a, b)
	}
}

func TestSelectDeterministicAcrossEngines(t *testing.T) {
	tr := sampleTrace()
	a, err := NewEngine(StrategyAny).Select(tr, 7)
	if err != nil {
		t.Fatalf("Select #1: %v", err)
	}
	b, err := NewEngine(StrategyAny).Select(tr, 7)
	if err != nil {
		t.Fatalf("Select #2: %v", err)
	}
	if a != b {
		t.Fatalf("separate engines with same seed diverged: %+v vs %+v", a, b)
	}
}

func TestSelectCrashPointIsValidPosition(t *testing.T) {
	e := NewEngine(StrategyAny)
	tr := sampleTrace()
	for seed := int64(0); seed < 50; seed++ {
		cp, err := e.Select(tr, seed)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		found := false
		for _, op := range tr.Operations {
			if op.Seq == cp.Seq {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("seed %d: crash point seq %d not in trace", seed, cp.Seq)
		}
		if cp.Side != model.CrashBefore && cp.Side != model.CrashAfter {
			t.Fatalf("seed %d: invalid side %v", seed, cp.Side)
		}
	}
}

func TestBarrierStrategyOnlySelectsBarriers(t *testing.T) {
	e := NewEngine(StrategyBarrier)
	tr := sampleTrace()
	for seed := int64(0); seed < 50; seed++ {
		cp, err := e.Select(tr, seed)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		var chosen model.Operation
		for _, op := range tr.Operations {
			if op.Seq == cp.Seq {
				chosen = op
				break
			}
		}
		if !chosen.IsBarrier() {
			t.Fatalf("seed %d: barrier strategy selected non-barrier op %+v", seed, chosen)
		}
	}
}

func TestBarrierStrategyErrorsOnNoBarriers(t *testing.T) {
	e := NewEngine(StrategyBarrier)
	tr := trace.New()
	tr.Operations = []model.Operation{
		{Seq: 1, Kind: model.OpWrite, Target: "a", Offset: 0, Payload: []byte("x")},
		{Seq: 2, Kind: model.OpAppend, Target: "a", Payload: []byte("y")},
	}
	if _, err := e.Select(tr, 1); err == nil {
		t.Fatal("expected error for barrier strategy with no barriers")
	}
}

func TestSelectNilTrace(t *testing.T) {
	e := NewEngine(StrategyAny)
	if _, err := e.Select(nil, 1); err == nil {
		t.Fatal("expected error for nil trace")
	}
}

func TestSelectEmptyTrace(t *testing.T) {
	e := NewEngine(StrategyAny)
	if _, err := e.Select(trace.New(), 1); err == nil {
		t.Fatal("expected error for empty trace")
	}
}

func TestStrategyString(t *testing.T) {
	if StrategyAny.String() != "any" {
		t.Fatalf("StrategyAny.String() = %q", StrategyAny.String())
	}
	if StrategyBarrier.String() != "barrier" {
		t.Fatalf("StrategyBarrier.String() = %q", StrategyBarrier.String())
	}
}

func TestDifferentSeedsTendToDiffer(t *testing.T) {
	// Not a hard guarantee, but with 5 candidates × 2 sides = 10 outcomes,
	// 100 seeds must produce more than one distinct crash point.
	e := NewEngine(StrategyAny)
	tr := sampleTrace()
	seen := map[model.CrashPoint]bool{}
	for seed := int64(0); seed < 100; seed++ {
		cp, err := e.Select(tr, seed)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		seen[cp] = true
	}
	if len(seen) < 2 {
		t.Fatalf("100 seeds produced only %d distinct crash points; expected variety", len(seen))
	}
}
