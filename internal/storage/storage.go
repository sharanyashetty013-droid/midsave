// Package storage implements the storage model for Midsave v2.
//
// The storage model wraps model.State and applies operations in sequence,
// stopping at a crash point. It is the runtime used by the recovery engine
// (#16) and by replay (#18).
//
// The storage model never touches the filesystem. Materializing recovered
// state to disk is the recovery engine's job.
package storage

import (
	"fmt"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
)

// StorageModel applies operations to a model.State and simulates crashes.
//
// It is single-threaded and deterministic: same operations + same crash point
// => identical recovered state.
type StorageModel struct {
	state *model.State
}

// NewStorageModel returns an empty storage model.
func NewStorageModel() *StorageModel {
	return &StorageModel{state: model.NewState()}
}

// Apply applies a single operation to the volatile layer.
//
// It does not validate sequence ordering — that is trace.Validate's job.
// It returns an error only for malformed operations (empty target, unknown
// kind).
func (m *StorageModel) Apply(op model.Operation) error {
	if op.Target == "" {
		return fmt.Errorf("storage: op %d: empty target", op.Seq)
	}
	switch op.Kind {
	case model.OpWrite, model.OpAppend, model.OpTruncate, model.OpRename, model.OpFsync:
	default:
		return fmt.Errorf("storage: op %d: unknown kind %d", op.Seq, op.Kind)
	}
	m.state.Apply(op)
	return nil
}

// ApplyUntil applies operations from ops up to the crash point, then discards
// volatile state (the crash) and returns the recovered state.
//
// CrashBefore{Seq: n} applies ops with Seq < n and stops.
// CrashAfter{Seq: n} applies ops with Seq <= n and stops.
//
// The applied slice must be in sequence order; this function does not reorder.
// If the crash point's Seq does not appear in ops, ApplyUntil returns an error.
func (m *StorageModel) ApplyUntil(ops []model.Operation, cp model.CrashPoint) (*model.State, error) {
	found := false
	for _, op := range ops {
		if cp.Side == model.CrashBefore && op.Seq >= cp.Seq {
			if op.Seq == cp.Seq {
				found = true
			}
			break
		}
		if cp.Side == model.CrashAfter && op.Seq > cp.Seq {
			break
		}
		if err := m.Apply(op); err != nil {
			return nil, err
		}
		if cp.Side == model.CrashAfter && op.Seq == cp.Seq {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("storage: crash point %+v not found in operations", cp)
	}
	m.state.Discard()
	return m.state.Recover(), nil
}

// State returns the current state. Callers must not mutate the returned state.
func (m *StorageModel) State() *model.State { return m.state }

// Reset clears the storage model to its initial empty state.
func (m *StorageModel) Reset() {
	m.state = model.NewState()
}
