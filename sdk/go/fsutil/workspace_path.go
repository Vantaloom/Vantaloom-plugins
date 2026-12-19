package fsutil

import (
	"bytes"
	"os"
	"path"
	"runtime"
	"strings"
)

// CanonicalWorkspacePath normalizes a workspace directory path for the current runtime OS.
func CanonicalWorkspacePath(p string) string {
	return CanonicalWorkspacePathForOS(runtime.GOOS, p)
}

// CanonicalWorkspacePathForOS normalizes a workspace directory path purely according to `goos`
// (never binding separator behavior to the compiling/running host OS).
//
// Rules:
//   - "windows": normalizes `/` and `\` to `\`, strips `\\?\` prefix, cleans `.` and `..`,
//     trims trailing `\` (except drive root `c:\`), and lowercases for case-insensitive matching.
//   - "darwin": cleans POSIX `/`, strips macOS firmlink/symlink prefix `/private/tmp` -> `/tmp`
//     and `/private/var` -> `/var` at exact segment boundaries, and trims trailing `/`.
//   - "linux" and other POSIX: cleans POSIX `/` and preserves exact case sensitivity.
func CanonicalWorkspacePathForOS(goos, p string) string {
	raw := strings.TrimSpace(p)
	if raw == "" {
		return ""
	}
	if strings.EqualFold(goos, "windows") {
		s := strings.ReplaceAll(raw, "/", `\`)
		s = strings.TrimPrefix(s, `\\?\`)
		isUNC := strings.HasPrefix(s, `\\`)
		slash := strings.ReplaceAll(s, `\`, "/")
		if isUNC {
			cleaned := path.Clean("/" + strings.TrimLeft(slash, "/"))
			res := `\\` + strings.TrimPrefix(strings.ReplaceAll(cleaned, "/", `\`), `\`)
			return strings.ToLower(res)
		}
		drive := ""
		if len(slash) >= 2 && slash[1] == ':' {
			drive = strings.ToLower(slash[:2])
			slash = slash[2:]
		}
		if strings.HasPrefix(slash, "/") {
			cleaned := path.Clean(slash)
			if cleaned == "/" {
				if drive != "" {
					return drive + `\`
				}
				return `\`
			}
			return drive + strings.ToLower(strings.ReplaceAll(cleaned, "/", `\`))
		}
		cleaned := path.Clean(slash)
		return drive + strings.ToLower(strings.ReplaceAll(cleaned, "/", `\`))
	}

	cleaned := path.Clean(raw)
	if strings.EqualFold(goos, "darwin") {
		switch {
		case cleaned == "/private/tmp":
			cleaned = "/tmp"
		case strings.HasPrefix(cleaned, "/private/tmp/"):
			cleaned = "/tmp/" + strings.TrimPrefix(cleaned, "/private/tmp/")
		case cleaned == "/private/var":
			cleaned = "/var"
		case strings.HasPrefix(cleaned, "/private/var/"):
			cleaned = "/var/" + strings.TrimPrefix(cleaned, "/private/var/")
		}
	}
	return cleaned
}

// SameWorkspacePath reports whether `a` and `b` refer to the same non-empty workspace path on the current OS.
func SameWorkspacePath(a, b string) bool {
	return SameWorkspacePathForOS(runtime.GOOS, a, b)
}

// SameWorkspacePathForOS reports whether `a` and `b` refer to the same non-empty workspace path on `goos`.
func SameWorkspacePathForOS(goos, a, b string) bool {
	ca := CanonicalWorkspacePathForOS(goos, a)
	cb := CanonicalWorkspacePathForOS(goos, b)
	return ca != "" && ca == cb
}

// AtomicWriteTextPreservingEOL normalizes `content` line endings while preserving `\r\n` (CRLF)
// whenever `dst` already exists on disk with CRLF line endings, avoiding whole-file dirty diffs on Windows.
func AtomicWriteTextPreservingEOL(dst string, content string, syncDisk bool) error {
	cleanLF := NormalizeLF(content)
	useCRLF := false
	if existing, err := os.ReadFile(dst); err == nil && bytes.Contains(existing, []byte("\r\n")) {
		useCRLF = true
	}
	out := cleanLF
	if useCRLF {
		out = strings.ReplaceAll(cleanLF, "\n", "\r\n")
	}
	return AtomicWriteFile(dst, []byte(out), syncDisk)
}
