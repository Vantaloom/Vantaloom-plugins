package adapterkit

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// CopyUserFileIfPresent copies one of the user's own files (an instruction file such as CLAUDE.md) into an isolated
// agent home, private (0600). The user not having it is fine; failing to read or write it is an error — otherwise the
// agent would start without the user's rules and nobody would know.
func CopyUserFileIfPresent(src, dst string) error {
	raw, err := os.ReadFile(src)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", src, err)
	}
	if err := WritePrivateFile(dst, raw); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	return nil
}

// CopyUserTreeIfPresent copies one of the user's folders (rules/, prompts/, skills/) the same way. Sub-folders named in
// skipDirs (case-insensitive, e.g. Codex's own ".system") stay out; links and devices are skipped.
func CopyUserTreeIfPresent(srcDir, dstDir string, skipDirs ...string) error {
	st, err := os.Stat(srcDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat %s: %w", srcDir, err)
	}
	if !st.IsDir() {
		return fmt.Errorf("%s is not a folder", srcDir)
	}
	skipped := func(name string) bool {
		return slices.ContainsFunc(skipDirs, func(s string) bool { return strings.EqualFold(s, name) })
	}
	return filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != srcDir && skipped(d.Name()) {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dstDir, rel), 0o700)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return CopyUserFileIfPresent(path, filepath.Join(dstDir, rel))
	})
}
