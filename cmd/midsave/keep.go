package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// A session uses one private directory for all of its runs. The timestamp is
// readable; MkdirTemp keeps simultaneous invocations from sharing a directory.
type brokenSession struct {
	root string
	dir  string
}

func (s *brokenSession) check(checker, clean string, run int) ([]byte, error) {
	parts := strings.Fields(checker)
	cmd := exec.Command(parts[0], parts[1:]...)
	if s.root == "" {
		return cmd.Output()
	}
	if s.dir == "" {
		if err := os.MkdirAll(s.root, 0700); err != nil {
			return nil, err
		}
		dir, err := os.MkdirTemp(s.root, time.Now().UTC().Format("20060102T150405Z")+"-")
		if err != nil {
			return nil, err
		}
		s.dir = dir
	}

	path := filepath.Join(s.dir, fmt.Sprintf("run-%d", run))
	copyErr := copySnapshot(clean, path)
	if copyErr != nil {
		var pathErr *os.PathError
		if !errors.As(copyErr, &pathErr) || pathErr.Path != clean || !errors.Is(pathErr, os.ErrNotExist) {
			return nil, fmt.Errorf("snapshot run %d: %w", run, copyErr)
		}
	}
	out, err := cmd.Output()
	if _, broken := err.(*exec.ExitError); broken {
		if copyErr != nil {
			// No pre-check file: don't save data the checker may have created.
			fmt.Fprintf(os.Stderr, "warning: run %d: no file to keep; %q was missing before the checker ran\n", run, clean)
		}
	} else if copyErr == nil {
		if removeErr := os.Remove(path); removeErr != nil {
			return out, fmt.Errorf("discard snapshot for run %d: %w", run, removeErr)
		}
	}
	return out, err
}

// copySnapshot exclusively creates a copy before the checker can modify clean.
func copySnapshot(clean, path string) error {
	info, err := os.Lstat(clean)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%q is not a regular file", clean)
	}
	src, err := os.Open(clean)
	if err != nil {
		return err
	}
	defer src.Close()
	opened, err := src.Stat()
	if err != nil {
		return err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return fmt.Errorf("%q is no longer the same regular file", clean)
	}
	dst, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(dst, src)
	if err := errors.Join(copyErr, dst.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
