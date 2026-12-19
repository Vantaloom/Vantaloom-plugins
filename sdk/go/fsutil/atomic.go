package fsutil

import (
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

	var renameErr error
	attempts := 1
	if runtime.GOOS == "windows" {
		attempts = 6
	}
	for i := range attempts {
		renameErr = os.Rename(tmpName, dst)
		if renameErr == nil {
			break
		}
		if i+1 < attempts {
			time.Sleep(time.Duration(i+1) * 5 * time.Millisecond)
		}
	}
	if renameErr != nil {
		_ = os.Remove(tmpName)
		return renameErr
	}
	if syncDisk && runtime.GOOS != "windows" {
		if df, dErr := os.Open(dir); dErr == nil {
			_ = df.Sync()
			_ = df.Close()
		}
	}
	return nil
}
