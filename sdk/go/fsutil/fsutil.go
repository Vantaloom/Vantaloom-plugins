// Package fsutil provides canonical single-pass line-ending normalization, cross-OS filename validation,
// and `.gitignore`-aware workspace path filtering shared across Vantaloom v3 plugins and SDK packages.
package fsutil

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
)

var (
	ErrInvalidLeafName = errors.New("fsutil: invalid or OS-reserved entry name")
)

var windowsReservedNames = map[string]struct{}{
	"CON": {}, "PRN": {}, "AUX": {}, "NUL": {},
	"COM1": {}, "COM2": {}, "COM3": {}, "COM4": {}, "COM5": {}, "COM6": {}, "COM7": {}, "COM8": {}, "COM9": {},
	"LPT1": {}, "LPT2": {}, "LPT3": {}, "LPT4": {}, "LPT5": {}, "LPT6": {}, "LPT7": {}, "LPT8": {}, "LPT9": {},
}

// NormalizeLF converts `\r\n` and bare `\r` into `\n` in a single pass, returning `s` with zero heap allocation
// when no `\r` byte is present.
func NormalizeLF(s string) string {
	firstCR := strings.IndexByte(s, '\r')
	if firstCR < 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	b.WriteString(s[:firstCR])
	for i := firstCR; i < len(s); i++ {
		if s[i] == '\r' {
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			b.WriteByte('\n')
		} else {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// NormalizeLFWithCount normalizes `\r\n` and bare `\r` into `\n` and returns both the clean string and logical line count.
func NormalizeLFWithCount(s string) (clean string, lineCount uint32) {
	if len(s) == 0 {
		return "", 0
	}
	clean = NormalizeLF(s)
	if len(clean) == 0 {
		return "", 0
	}
	lines := uint32(strings.Count(clean, "\n")) + 1
	if clean[len(clean)-1] == '\n' {
		lines--
	}
	return clean, lines
}

// NormalizeLFBytes converts `\r\n` and bare `\r` into `\n` from a byte slice.
func NormalizeLFBytes(raw []byte) string {
	if !bytes.ContainsRune(raw, '\r') {
		return string(raw)
	}
	return NormalizeLF(string(raw))
}

// ValidateLeafName enforces cross-OS (Windows + macOS + Linux) safe single-segment filenames.
func ValidateLeafName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed == "." || trimmed == ".." {
		return ErrInvalidLeafName
	}
	if strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return ErrInvalidLeafName
	}
	for _, r := range name {
		if r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return ErrInvalidLeafName
		}
	}
	stem := trimmed
	if dot := strings.IndexByte(stem, '.'); dot >= 0 {
		stem = stem[:dot]
	}
	if _, reserved := windowsReservedNames[strings.ToUpper(stem)]; reserved {
		return ErrInvalidLeafName
	}
	return nil
}

type ignoreRule struct {
	negated  bool
	dirOnly  bool
	anchored bool
	pattern  string
}

// IgnoreMatcher evaluates default VCS/build exclusions, workspace `.gitignore` rules, and user-configured extra globs.
type IgnoreMatcher struct {
	defaultDirs map[string]struct{}
	rules       []ignoreRule
}

var builtinIgnoredDirs = []string{
	".git", "node_modules", ".next", ".turbo", ".hg", ".svn",
}

// LoadIgnoreMatcher parses `<workspaceRoot>/.gitignore` (if present) and combines it with `extraGlobs`.
func LoadIgnoreMatcher(workspaceRoot string, extraGlobs []string) *IgnoreMatcher {
	m := &IgnoreMatcher{
		defaultDirs: make(map[string]struct{}, len(builtinIgnoredDirs)),
	}
	for _, d := range builtinIgnoredDirs {
		m.defaultDirs[d] = struct{}{}
	}
	if workspaceRoot != "" {
		if f, err := os.Open(filepath.Join(workspaceRoot, ".gitignore")); err == nil {
			scanner := bufio.NewScanner(f)
			for scanner.Scan() {
				m.addPattern(scanner.Text())
			}
			_ = f.Close()
		}
	}
	for _, g := range extraGlobs {
		m.addPattern(g)
	}
	return m
}

func (m *IgnoreMatcher) addPattern(raw string) {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "#") {
		return
	}
	var r ignoreRule
	if strings.HasPrefix(line, "!") {
		r.negated = true
		line = strings.TrimSpace(line[1:])
	}
	line = strings.ReplaceAll(line, "\\", "/")
	if strings.HasSuffix(line, "/") {
		r.dirOnly = true
		line = strings.TrimSuffix(line, "/")
	}
	if strings.HasPrefix(line, "/") {
		r.anchored = true
		line = strings.TrimPrefix(line, "/")
	} else if strings.Contains(line, "/") {
		r.anchored = true
	}
	if line == "" {
		return
	}
	r.pattern = line
	m.rules = append(m.rules, r)
}

// ShouldIgnore returns true if `relSlash` (forward-slash path relative to workspace root) should be skipped.
func (m *IgnoreMatcher) ShouldIgnore(relSlash string, isDir bool) bool {
	if m == nil {
		return false
	}
	relSlash = strings.Trim(strings.ReplaceAll(relSlash, "\\", "/"), "/")
	if relSlash == "" {
		return false
	}
	base := path.Base(relSlash)
	if isDir {
		if _, skip := m.defaultDirs[base]; skip {
			return true
		}
	}
	ignored := false
	for _, r := range m.rules {
		if r.dirOnly && !isDir {
			continue
		}
		target := base
		if r.anchored {
			target = relSlash
		}
		matched, err := path.Match(r.pattern, target)
		if err != nil {
			continue
		}
		if !matched && r.anchored && strings.HasPrefix(relSlash, strings.TrimSuffix(r.pattern, "/*")+"/") {
			matched = true
		}
		if matched {
			ignored = !r.negated
		}
	}
	return ignored
}
