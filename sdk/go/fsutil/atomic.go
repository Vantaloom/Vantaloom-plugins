package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// AtomicWriteFile writes `data` to a sibling temporary file (optionally syncing file + Unix directory metadata)
// and atomically renames it over `dst`, retrying transient Windows sharing-violation rename races with backoff.
func AtomicWriteFile(dst string, data []byte, syncDisk bool) error {
	perm := os.FileMode(0o644)
	if st, err := os.Stat(dst); err == nil {
		perm = st.Mode().Perm()
	}
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".vtl-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if syncDisk {
		if err := tmp.Sync(); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
			return err
		}
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	_ = os.Chmod(tmpName, perm)

	if err := Rename(tmpName, dst); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if syncDisk && runtime.GOOS != "windows" {
		if df, dErr := os.Open(dir); dErr == nil {
			_ = df.Sync()
			_ = df.Close()
		}
	}
	return nil
}

// Rename moves src over dst. On Windows it is patient for about two seconds: a virus scanner or the search index opens
// new files for a moment, and meanwhile they cannot be moved or replaced.
func Rename(src, dst string) error {
	err := os.Rename(src, dst)
	if runtime.GOOS != "windows" {
		return err
	}
	for wait := 5 * time.Millisecond; err != nil && !errors.Is(err, os.ErrNotExist) && wait <= time.Second; wait *= 2 {
		time.Sleep(wait)
		err = os.Rename(src, dst)
	}
	return err
}
