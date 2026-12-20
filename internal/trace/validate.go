package trace

import (
	"fmt"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
)

// ValidationError reports a structural problem with a trace.
type ValidationError struct {
	// Seq is the offending operation's sequence number, or 0 if the problem
	// is at the top level.
	Seq int
	// Field is the offending field name.
	Field string
	// Reason is a human-readable explanation.
	Reason string
}

func (e *ValidationError) Error() string {
	if e.Seq > 0 {
		return fmt.Sprintf("trace: op %d: %s: %s", e.Seq, e.Field, e.Reason)
	}
	return fmt.Sprintf("trace: %s: %s", e.Field, e.Reason)
}

// Validate checks every rule in docs/persistence-trace-format.md.
func (t *Trace) Validate() error {
	if t.Version != Version {
		return &ValidationError{
			Field:  "version",
			Reason: fmt.Sprintf("unsupported version %d (supported: %d)", t.Version, Version),
		}
	}
	if len(t.Operations) == 0 {
		return &ValidationError{
			Field:  "operations",
			Reason: "trace has no operations",
		}
	}
	var prev model.Seq
	for i, op := range t.Operations {
		if err := validateOp(op); err != nil {
			if ve, ok := err.(*ValidationError); ok {
				ve.Seq = int(op.Seq)
			}
			return err
		}
		if i == 0 {
			if op.Seq != 1 {
				return &ValidationError{Seq: int(op.Seq), Field: "seq", Reason: "first seq must be 1"}
			}
		} else if op.Seq != prev+1 {
			return &ValidationError{
				Seq:    int(op.Seq),
				Field:  "seq",
				Reason: fmt.Sprintf("seq must be strictly increasing by 1 (prev %d, got %d)", prev, op.Seq),
			}
		}
		prev = op.Seq
	}
	return nil
}

func validateOp(op model.Operation) error {
	if op.Target == "" {
		return &ValidationError{Field: "target", Reason: "target must not be empty"}
	}
	switch op.Kind {
	case model.OpWrite, model.OpAppend, model.OpTruncate, model.OpRename, model.OpFsync:
	default:
		return &ValidationError{Field: "kind", Reason: fmt.Sprintf("unknown kind %q", op.Kind.String())}
	}
	switch op.Kind {
	case model.OpWrite, model.OpTruncate:
		if op.Offset < 0 {
			return &ValidationError{Field: "offset", Reason: "offset must be >= 0"}
		}
	case model.OpRename:
		if op.Path == "" {
			return &ValidationError{Field: "path", Reason: "rename requires non-empty path"}
		}
	}
	return nil
}
