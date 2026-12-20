// Package recovery implements the post-crash recovery engine for Midsave v2.
//
// The recovery engine takes a trace and a crash point, reconstructs the
// recovered state via storage.ApplyUntil, and materializes the durable layer
// to the filesystem so the existing --check contract works unchanged.
package recovery

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
	"github.com/sharanyashetty013-droid/midsave/internal/storage"
	"github.com/sharanyashetty013-droid/midsave/internal/trace"
)

// Recovery reconstructs and materializes post-crash state.
type Recovery struct{}

// NewRecovery returns a Recovery engine.
func NewRecovery() *Recovery {
	return &Recovery{}
}

// Recover reconstructs the durable state at the given crash point.
//
// It runs storage.ApplyUntil(trace.Operations, cp) and returns the recovered
// state. It does not touch the filesystem; use Materialize for that.
func (r *Recovery) Recover(tr *trace.Trace, cp model.CrashPoint) (*model.State, error) {
	if tr == nil {
		return nil, fmt.Errorf("recovery: nil trace")
	}
	m := storage.NewStorageModel()
	state, err := m.ApplyUntil(tr.Operations, cp)
	if err != nil {
		return nil, fmt.Errorf("recovery: %w", err)
	}
	return state, nil
}

// Materialize writes the durable layer of state to dir.
//
// Each durable target is written atomically: a temp file in the same
// directory is written, then os.Rename moves it into place. This ensures a
// materialization interrupted mid-write never leaves a partially-written
// file where a checker expects a complete one.
//
// Only durable state is written. Volatile state is discarded (that is the
// crash).
//
// Materialization is not transactional across targets: if a write fails
// partway through, previously-materialized targets are left in place.
func (r *Recovery) Materialize(state *model.State, dir string) error {
	if state == nil {
		return fmt.Errorf("recovery: nil state")
	}
	durable := state.Durable()
	if len(durable) == 0 {
		return nil // nothing to materialize
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("recovery: mkdir %s: %w", dir, err)
	}
	for target, content := range durable {
		if err := writeAtomic(dir, target, content); err != nil {
			return fmt.Errorf("recovery: materialize %s: %w", target, err)
		}
	}
	return nil
}

// writeAtomic writes content to filepath.Join(dir, target) via temp file +
// rename.
func writeAtomic(dir, target string, content []byte) error {
	full := filepath.Join(dir, target)
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(full), ".midsave-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, 0644); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, full); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}
