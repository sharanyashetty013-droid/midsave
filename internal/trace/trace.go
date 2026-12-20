// Package trace defines the versioned persistence trace format and the
// instrumentation contract for Midsave v2.
//
// A trace is the ordered sequence of persistence operations an application
// emitted during a run. The recorder writes it; the durability engine, crash
// injection engine, and recovery engine consume it. Traces are the unit of
// reproducibility: same trace + same seed + same crash point => identical
// recovered state.
//
// See docs/persistence-trace-format.md for the full specification.
package trace

import (
	"encoding/json"
	"fmt"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
)

// Version is the current trace schema version.
const Version = 1

// Trace is a recorded sequence of persistence operations.
//
// The JSON encoding is the wire format; see docs/persistence-trace-format.md.
type Trace struct {
	// Version is the schema version. Must equal Version for traces this
	// package produces. Readers reject unsupported versions.
	Version int `json:"version"`
	// Operations is the ordered operation stream. Seq values must be
	// strictly increasing and start at 1.
	Operations []model.Operation `json:"operations"`
	// Meta is free-form metadata (app name, run id, seed). It must not
	// affect replay; the model never reads it.
	Meta map[string]string `json:"meta,omitempty"`
}

// New returns an empty Trace with the current schema version and an
// initialized operation slice.
func New() *Trace {
	return &Trace{
		Version:    Version,
		Operations: make([]model.Operation, 0),
	}
}

// Marshal serializes the trace to canonical JSON.
//
// Canonical means deterministic field order and no trailing whitespace, so
// traces are diffable and hashable.
func (t *Trace) Marshal() ([]byte, error) {
	if t.Version == 0 {
		t.Version = Version
	}
	return json.MarshalIndent(t, "", "  ")
}

// Unmarshal parses a trace from JSON and validates it.
//
// Returns a *ValidationError if the trace is structurally invalid or uses an
// unsupported version.
func Unmarshal(data []byte) (*Trace, error) {
	var t Trace
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, fmt.Errorf("trace: parse json: %w", err)
	}
	if err := t.Validate(); err != nil {
		return nil, err
	}
	return &t, nil
}
