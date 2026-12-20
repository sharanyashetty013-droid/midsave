// Package sdk provides the ergonomic Go instrumentation SDK for Midsave v2.
//
// The SDK wraps recorder.Recorder with a session lifecycle, nil-session
// safety, and a save-to-file helper. Applications call Session.Emit* methods
// alongside their real I/O to record persistence operations.
//
// Sessions are single-threaded by construction. See
// docs/go-instrumentation-sdk.md for the full contract and patterns.
package sdk

import (
	"fmt"
	"os"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
	"github.com/sharanyashetty013-droid/midsave/internal/recorder"
	"github.com/sharanyashetty013-droid/midsave/internal/trace"
)

// Session records persistence operations from an instrumented application.
//
// A nil *Session is a valid "not instrumented" session. All Emit* methods
// on a nil Session are no-ops returning 0. This lets applications write
// instrumentation unconditionally and pass nil when recording is disabled.
type Session struct {
	rec     *recorder.Recorder
	closed  bool
}

// Start returns a new Session ready to record operations.
//
// Callers are responsible for calling Close() when the session is done.
// Close is idempotent.
func Start() *Session {
	return &Session{rec: recorder.NewRecorder()}
}

// Write records a write operation. Returns the assigned Seq, or 0 if the
// session is nil or closed.
func (s *Session) Write(target string, offset int64, payload []byte) model.Seq {
	if s == nil || s.closed {
		return 0
	}
	return s.rec.EmitWrite(target, offset, payload)
}

// Append records an append operation. Returns the assigned Seq, or 0 if the
// session is nil or closed.
func (s *Session) Append(target string, payload []byte) model.Seq {
	if s == nil || s.closed {
		return 0
	}
	return s.rec.EmitAppend(target, payload)
}

// Truncate records a truncate operation. Returns the assigned Seq, or 0 if
// the session is nil or closed.
func (s *Session) Truncate(target string, offset int64) model.Seq {
	if s == nil || s.closed {
		return 0
	}
	return s.rec.EmitTruncate(target, offset)
}

// Rename records a rename operation. Returns the assigned Seq, or 0 if the
// session is nil or closed.
func (s *Session) Rename(target, path string) model.Seq {
	if s == nil || s.closed {
		return 0
	}
	return s.rec.EmitRename(target, path)
}

// Fsync records a durability barrier. Returns the assigned Seq, or 0 if the
// session is nil or closed.
func (s *Session) Fsync(target string) model.Seq {
	if s == nil || s.closed {
		return 0
	}
	return s.rec.EmitFsync(target)
}

// Trace returns the recorded trace. Returns an error if the session is nil,
// closed, or has no recorded operations.
func (s *Session) Trace() (*trace.Trace, error) {
	if s == nil {
		return nil, fmt.Errorf("sdk: nil session")
	}
	if s.closed {
		return nil, fmt.Errorf("sdk: session is closed")
	}
	return s.rec.Trace()
}

// Save writes the recorded trace to path as JSON.
func (s *Session) Save(path string) error {
	tr, err := s.Trace()
	if err != nil {
		return err
	}
	raw, err := tr.Marshal()
	if err != nil {
		return fmt.Errorf("sdk: marshal trace: %w", err)
	}
	if err := os.WriteFile(path, raw, 0644); err != nil {
		return fmt.Errorf("sdk: write trace %s: %w", path, err)
	}
	return nil
}

// Close marks the session closed. Subsequent Emit* calls are no-ops
// returning 0. Close is idempotent and safe on nil.
func (s *Session) Close() error {
	if s == nil {
		return nil
	}
	s.closed = true
	return nil
}

// Len returns the number of recorded operations. Returns 0 for a nil or
// closed session.
func (s *Session) Len() int {
	if s == nil || s.closed {
		return 0
	}
	return s.rec.Len()
}

// Sink is the interface implemented by Session for future extensibility.
//
// v2 ships only Session; the interface exists so applications can supply a
// custom sink without changing instrumentation code.
type Sink interface {
	Record(op model.Operation) error
	Close() error
}

// Record implements Sink for Session.
func (s *Session) Record(op model.Operation) error {
	if s == nil || s.closed {
		return nil
	}
	switch op.Kind {
	case model.OpWrite:
		s.Write(op.Target, op.Offset, op.Payload)
	case model.OpAppend:
		s.Append(op.Target, op.Payload)
	case model.OpTruncate:
		s.Truncate(op.Target, op.Offset)
	case model.OpRename:
		s.Rename(op.Target, op.Path)
	case model.OpFsync:
		s.Fsync(op.Target)
	default:
		return fmt.Errorf("sdk: unknown op kind %d", op.Kind)
	}
	return nil
}
