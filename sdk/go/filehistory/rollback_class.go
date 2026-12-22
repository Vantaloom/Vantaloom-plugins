package filehistory

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"vantaloom.dev/sdk/go/proc"
)

func SafeScanRoot(root string) bool {
	if !filepath.IsAbs(root) || filepath.Dir(root) == root || IsProtectedPath(root) {
		return false
	}
	for p := root; p != filepath.Dir(p); p = filepath.Dir(p) {
		st, e := os.Lstat(p)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	return true
}

// Rollback decisions are evidence for the preview, never write permissions.
type Decision struct {
	Source     string
	Reason     string
	Score      float64
	Confidence *float64
	Excluded   bool
}

func confidence(v float64) *float64 { return &v }
func IsProtectedPath(path string) bool {
	parts := strings.Split(filepath.ToSlash(strings.ToLower(filepath.Clean(path))), "/")
	for i, x := range parts {
		switch x {
		case ".git", ".svn", ".hg", ".jj", ".ssh", ".gnupg", ".aws", ".kube", ".env", ".npmrc", ".netrc", ".git-credentials", "id_rsa", "id_ed25519":
			return true
		case ".vantaloom":
			if i+1 >= len(parts) || (parts[i+1] != "skills" && parts[i+1] != "memory" && parts[i+1] != "rules") {
				return true
			}
		}
		if (strings.HasPrefix(x, ".env.") && !strings.HasSuffix(x, ".example")) || strings.HasSuffix(x, ".pem") || strings.HasSuffix(x, ".pfx") {
			return true
		}
	}
	return false
}
func IsBuildBinary(data []byte) bool {
	for _, prefix := range []string{"\x7fELF", "MZ", "\x00asm", "\xca\xfe\xba\xbe", "\xfe\xed\xfa\xce", "\xfe\xed\xfa\xcf", "\xce\xfa\xed\xfe", "\xcf\xfa\xed\xfe", "!<arch>\n"} {
		if bytes.HasPrefix(data, []byte(prefix)) {
			return true
		}
	}
	return false
}
func Classify(path string, isDir, tracked, explicit bool, head []byte) Decision {
	if IsProtectedPath(path) {
		return Decision{"rule", "protected", 0, confidence(1), true}
	}
	if !isDir && IsBuildBinary(head) {
		return Decision{"rule", "compiled", 0, confidence(1), true}
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".zip", ".tar", ".tgz", ".gz", ".rar", ".7z", ".dmg", ".war", ".exe", ".dll", ".so", ".dylib", ".lib", ".a", ".o", ".obj", ".pdb", ".pyc", ".class", ".jar", ".apk", ".wasm", ".tsbuildinfo", ".tmp", ".log", ".sqlite-wal", ".sqlite-shm", ".map":
		return Decision{"rule", "build", 0, confidence(1), true}
	}
	if tracked {
		return Decision{"git", "tracked", 1, confidence(1), false}
	}
	if explicit {
		return Decision{"tool", "edited", 1, confidence(1), false}
	}
	for _, p := range strings.Split(strings.ToLower(filepath.ToSlash(path)), "/") {
		switch p {
		case "node_modules", ".next", "target", "dist", "build", ".cache", "__pycache__", "coverage":
			return Decision{"rule", "build", 0, confidence(1), true}
		}
	}
	switch strings.ToLower(filepath.Base(path)) {
	case "makefile", "dockerfile", "cargo.lock", "go.mod", "go.sum", "yarn.lock", "package-lock.json", "pnpm-lock.yaml", "package.json", "cargo.toml":
		return Decision{"rule", "project", 1, confidence(1), false}
	}
	switch ext {
	case ".go", ".py", ".rs", ".ts", ".js", ".jsx", ".tsx", ".mjs", ".java", ".kt", ".cs", ".c", ".cc", ".cpp", ".h", ".sh", ".ps1", ".bat", ".rb", ".md", ".html", ".css", ".sql", ".proto", ".vue", ".swift", ".zig", ".php", ".lua", ".yaml", ".yml", ".toml", ".ini", ".xml", ".svg":
		return Decision{"rule", "source", .98, confidence(.98), false}
	case ".png", ".jpg", ".jpeg", ".webp", ".woff", ".woff2", ".ico":
		return Decision{"rule", "asset", .9, confidence(.9), false}
	}
	return Decision{"heuristic", "unclassified", .5, nil, false}
}

// Git's tracked set is read once per root, outside the per-file hot path.
// Do not create an index, update refs, or run any worktree hooks.
func TrackedFiles(ctx context.Context, root string) map[string]bool {
	result := map[string]bool{}
	if _, e := os.Lstat(filepath.Join(root, ".git")); e != nil {
		return result
	}
	cmd, ok := proc.ResolveExecutable("git")
	if !ok {
		return result
	}
	c, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	var output bytes.Buffer
	p, e := proc.Start(c, proc.Spec{Path: cmd, Args: []string{"--no-optional-locks", "-c", "core.fsmonitor=false", "ls-files", "--cached", "-z"}, Dir: root, Stdout: &output})
	if e != nil || p.Wait() != nil {
		return result
	}
	for _, v := range strings.Split(output.String(), "\x00") {
		if v != "" && filepath.IsLocal(v) {
			result[comparePath(filepath.Join(root, filepath.FromSlash(v)))] = true
		}
	}
	return result
}

func (s *Scanner) EnableRollback(tracked map[string]bool) {
	s.rollback = true
	s.tracked = tracked
	s.parents = map[string]bool{}
	for p := range tracked {
		for d := filepath.Dir(p); d != filepath.Dir(d) && !s.parents[d]; d = filepath.Dir(d) {
			s.parents[d] = true
		}
	}
}
func (s *Scanner) skipRollback(root, path, rel string, dir bool) bool {
	if !s.rollback {
		return s.filter.skipPath(root, path, filepath.ToSlash(rel), dir)
	}
	if IsProtectedPath(path) {
		return true
	}
	key := comparePath(path)
	if s.tracked[key] || dir && s.parents[key] {
		return false
	}
	return s.filter.skipPath(root, path, filepath.ToSlash(rel), dir)
}
