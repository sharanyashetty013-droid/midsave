// Package crash implements deterministic crash-point selection for Midsave
// v2.
//
// Given a trace and a seed, the engine returns a model.CrashPoint. Same
// trace + same seed + same strategy => identical crash point. The engine
// never uses wall-clock time, global RNG state, or map iteration order.
package crash

import (
	"errors"
	"fmt"
	"math/rand"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
	"github.com/sharanyashetty013-droid/midsave/internal/trace"
)

// Strategy selects which operations are eligible for a crash point.
type Strategy int

const (
	// StrategyAny allows a crash point at any operation in the trace.
	StrategyAny Strategy = iota
	// StrategyBarrier restricts crash points to barriers (fsync operations).
	// If the trace has no barriers, Select returns an error.
	StrategyBarrier
)

// Engine selects deterministic crash points.
type Engine struct {
	strategy Strategy
}

// NewEngine returns an Engine configured with the given strategy.
func NewEngine(strategy Strategy) *Engine {
	return &Engine{strategy: strategy}
}

// Strategy returns the engine's configured strategy.
func (e *Engine) Strategy() Strategy { return e.strategy }

// Select returns a deterministic crash point for trace + seed.
//
// The same trace, seed, and strategy always produce the same CrashPoint.
// The returned CrashPoint is always a valid position in the trace.
//
// For StrategyBarrier, Select returns an error if the trace contains no
// barrier operations.
func (e *Engine) Select(tr *trace.Trace, seed int64) (model.CrashPoint, error) {
	if tr == nil {
		return model.CrashPoint{}, errors.New("crash: nil trace")
	}
	if len(tr.Operations) == 0 {
		return model.CrashPoint{}, errors.New("crash: trace has no operations")
	}

	candidates := e.candidates(tr)
	if len(candidates) == 0 {
		if e.strategy == StrategyBarrier {
			return model.CrashPoint{}, errors.New("crash: barrier strategy requires at least one fsync operation")
		}
		return model.CrashPoint{}, errors.New("crash: no eligible crash points")
	}

	// Scoped RNG: deterministic, independent per call, no global state.
	rng := rand.New(rand.NewSource(seed))
	op := candidates[rng.Intn(len(candidates))]
	side := model.CrashBefore
	if rng.Intn(2) == 1 {
		side = model.CrashAfter
	}
	return model.CrashPoint{Seq: op.Seq, Side: side}, nil
}

// candidates returns the operations eligible for crash selection under the
// engine's strategy, in trace order.
func (e *Engine) candidates(tr *trace.Trace) []model.Operation {
	switch e.strategy {
	case StrategyBarrier:
		out := make([]model.Operation, 0, len(tr.Operations))
		for _, op := range tr.Operations {
			if op.IsBarrier() {
				out = append(out, op)
			}
		}
		return out
	case StrategyAny:
		out := make([]model.Operation, len(tr.Operations))
		copy(out, tr.Operations)
		return out
	default:
		return nil
	}
}

// String returns a human-readable name for the strategy.
func (s Strategy) String() string {
	switch s {
	case StrategyAny:
		return "any"
	case StrategyBarrier:
		return "barrier"
	default:
		return fmt.Sprintf("unknown(%d)", int(s))
	}
}
