// Package recorder implements the operation recorder for Midsave v2.
//
// The recorder implements the instrumentation contract defined in
// docs/persistence-trace-format.md: applications call Emit* methods, the
// recorder assigns monotonic sequence numbers and accumulates a validated
// trace.Trace.
//
// The recorder is single-threaded by construction. It performs no I/O, touches
// no clocks or randomness, and copies payload bytes on input so callers may
// reuse their buffers safely.
package recorder

import (
	"errors"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
	"github.com/sharanyashetty013-droid/midsave/internal/trace"
)

// Recorder receives persistence operations and produces a trace.Trace.
//
// Recorder is not safe for concurrent use. An application that emits from
// multiple goroutines must serialize its calls.
type Recorder struct {
	ops []model.Operation
}

// NewRecorder returns an empty Recorder ready to receive operations.
func NewRecorder() *Recorder {
	return &Recorder{
		ops: make([]model.Operation, 0),
	}
}

// EmitWrite records a write operation and returns its sequence number.
//
// The payload slice is copied. The caller may mutate or reuse it after return.
func (r *Recorder) EmitWrite(target string, offset int64, payload []byte) model.Seq {
	return r.emit(model.Operation{
		Kind:    model.OpWrite,
		Target:  target,
		Offset:  offset,
		Payload: append([]byte(nil), payload...),
	})
}

// EmitAppend records an append operation and returns its sequence number.
func (r *Recorder) EmitAppend(target string, payload []byte) model.Seq {
	return r.emit(model.Operation{
		Kind:    model.OpAppend,
		Target:  target,
		Payload: append([]byte(nil), payload...),
	})
}

// EmitTruncate records a truncate operation and returns its sequence number.
func (r *Recorder) EmitTruncate(target string, offset int64) model.Seq {
	return r.emit(model.Operation{
		Kind:   model.OpTruncate,
		Target: target,
		Offset: offset,
	})
}

// EmitRename records a rename operation and returns its sequence number.
func (r *Recorder) EmitRename(target, path string) model.Seq {
	return r.emit(model.Operation{
		Kind:   model.OpRename,
		Target: target,
		Path:   path,
	})
}

// EmitFsync records a durability barrier and returns its sequence number.
func (r *Recorder) EmitFsync(target string) model.Seq {
	return r.emit(model.Operation{
		Kind:   model.OpFsync,
		Target: target,
	})
}

// emit assigns the next sequence number and appends the operation.
func (r *Recorder) emit(op model.Operation) model.Seq {
	seq := model.Seq(len(r.ops) + 1)
	op.Seq = seq
	r.ops = append(r.ops, op)
	return seq
}

// Len returns the number of recorded operations.
func (r *Recorder) Len() int { return len(r.ops) }

// Trace returns a trace.Trace containing the recorded operations.
//
// The returned trace is validated. A trace with no operations is returned as
// is; validation is the caller's concern when the run produced no
// persistence. Callers who expect a valid trace should treat an empty trace
// as an application bug.
func (r *Recorder) Trace() (*trace.Trace, error) {
	tr := trace.New()
	tr.Operations = make([]model.Operation, len(r.ops))
	copy(tr.Operations, r.ops)
	if len(tr.Operations) == 0 {
		return tr, errors.New("recorder: no operations recorded")
	}
	if err := tr.Validate(); err != nil {
		return nil, err
	}
	return tr, nil
}
