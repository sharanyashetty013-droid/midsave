package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// keepBroken saves a failed run's data before the next run cleans it up.
func keepBroken(dir, clean string, run int) error {
	if dir == "" {
		return nil
	}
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
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, fmt.Sprintf("run-%d", run))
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
