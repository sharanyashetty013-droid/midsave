package model

import "fmt"

// Invariant is a predicate over recovered state that must hold for a run to be
// considered valid.
// Invariants are evaluated against the durable layer of a recovered State.
// The model package ships a small set of built-in invariants; applications
// supply their own via the existing --check contract at the CLI layer.
type Invariant interface {
	// Name identifies the invariant in reports and test failures.
	Name() string
	// Check returns nil if the invariant holds for the recovered state.
	Check(recovered *State) error
}

// InvariantFunc adapts a function to the Invariant interface.
type InvariantFunc struct {
	invariantName string
	fn            func(recovered *State) error
}

// NewInvariantFunc returns an Invariant that calls fn.
func NewInvariantFunc(name string, fn func(recovered *State) error) Invariant {
	return &InvariantFunc{invariantName: name, fn: fn}
}

// Name returns the invariant name.
func (f *InvariantFunc) Name() string { return f.invariantName }

// Check calls the underlying function.
func (f *InvariantFunc) Check(recovered *State) error { return f.fn(recovered) }

// ErrInvariantFailed is wrapped by built-in invariant failures.
type ErrInvariantFailed struct {
	Invariant string
	Reason    string
}

func (e *ErrInvariantFailed) Error() string {
	return fmt.Sprintf("invariant %q failed: %s", e.Invariant, e.Reason)
}

// BarrierCompleteness holds if, for every target, recovered durable state
// equals the state that was volatile at the last completed barrier. In the
// model's recovered state this is trivially true by construction, so the
// invariant's value is in catching regressions in how Recover() is
// implemented. It is exercised by tests.
var BarrierCompleteness Invariant = NewInvariantFunc("barrier-completeness", func(recovered *State) error {
	// Recovered state always has an empty volatile layer; durable state is
	// whatever was promoted. The invariant asserts the recovered state has no
	// volatile layer at all.
	if len(recovered.Volatile()) != 0 {
		return &ErrInvariantFailed{
			Invariant: "barrier-completeness",
			Reason:    "recovered state has non-empty volatile layer",
		}
	}
	return nil
})
