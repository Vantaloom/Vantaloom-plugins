package filehistory

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if strings.HasSuffix(rel, "/") {
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// testRules 从内置默认出发改设置项。
func testRules(useBuiltin, useGitignore bool, extra, keep []string) *Rules {
	rules := DefaultRules()
	rules.Settings.UseBuiltin = useBuiltin
	rules.Settings.UseGitignore = useGitignore
	rules.Settings.ExtraExcludes = extra
	rules.Settings.KeepPatterns = keep
	return rules
}

func mustFilter(t *testing.T, rules *Rules) *Filter {
	t.Helper()
	filter, err := NewFilter(rules)
	if err != nil {
		t.Fatal(err)
	}
	return filter
}

func walkWithFilter(t *testing.T, root string, filter *Filter) []string {
	t.Helper()
	var kept []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || path == root {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		if filter.Skip(root, filepath.ToSlash(rel), entry.IsDir()) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.IsDir() {
			kept = append(kept, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := filter.Err(); err != nil {
		t.Fatalf("filter error: %v", err)
	}
	sort.Strings(kept)
	return kept
}

func TestFilterBuiltinAndGitignore(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".git/HEAD":                        "ref",
		".gitignore":                       "*.log\n/secret/\n!keep.log\nlocal/\n",
		"src/main.go":                      "package main",
		"src/app.log":                      "x",
		"src/keep.log":                     "x",
		"secret/a.txt":                     "x",
		"sub/secret/b.txt":                 "anchored rule must not match here",
		".gradle/caches/x.bin":             "x",
		"app/build/out.class":              "x",
		"app/src/Main.java":                "x",
		"node_modules/pkg/index.js":        "x",
		"py/__pycache__/m.cpython-312.pyc": "x",
		"py/m.py":                          "x",
		"pkg/.gitignore":                   "!*.log\ngen/\n",
		"pkg/debug.log":                    "deeper negation wins",
		"pkg/gen/a.txt":                    "x",
		"local/nested/.git/HEAD":           "nested repo under an ignored dir",
		"local/nested/.gitignore":          "tmp/\n",
		"local/nested/code.go":             "x",
		"local/nested/tmp/t.txt":           "x",
		"local/stray.txt":                  "excluded parent wins",
		"local/nested/inner/app.log":       "outer *.log does not cross into nested repo",
	})
	got := walkWithFilter(t, root, mustFilter(t, DefaultRules()))
	want := []string{
		".gitignore",
		"app/src/Main.java",
		"local/nested/.gitignore",
		"local/nested/code.go",
		"local/nested/inner/app.log",
		"pkg/.gitignore",
		"pkg/debug.log",
		"py/m.py",
		"src/keep.log",
		"src/main.go",
		"sub/secret/b.txt",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("kept:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestFilterConfigurable(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".gitignore":        "*.tmp\n",
		"a.tmp":             "x",
		"dist/bundle.js":    "x",
		"build/config.json": "x",
		"build/other.bin":   "x",
		"assets/gen/x.png":  "x",
		"assets/real.png":   "x",
	})
	filter := mustFilter(t, testRules(true, false, []string{"assets/gen/"}, []string{"dist/", "build/config.json"}))
	got := strings.Join(walkWithFilter(t, root, filter), ",")
	want := ".gitignore,a.tmp,assets/real.png,build/config.json,dist/bundle.js"
	if got != want {
		t.Fatalf("kept %s, want %s", got, want)
	}
	none := strings.Join(walkWithFilter(t, root, mustFilter(t, testRules(false, false, nil, nil))), ",")
	if !strings.Contains(none, "dist/bundle.js") || !strings.Contains(none, "a.tmp") {
		t.Fatalf("all exclusions off must keep everything, got %s", none)
	}
}

func TestFilterRootInsideRepo(t *testing.T) {
	repo := t.TempDir()
	writeTree(t, repo, map[string]string{
		".git/HEAD":          "ref",
		".gitignore":         "generated/\n",
		"svc/generated/a.go": "x",
		"svc/main.go":        "x",
	})
	got := strings.Join(walkWithFilter(t, filepath.Join(repo, "svc"), mustFilter(t, DefaultRules())), ",")
	if got != "main.go" {
		t.Fatalf("a workspace root inside a repo must inherit the repo-root .gitignore, got %s", got)
	}
}

func TestIgnoreGlobPatterns(t *testing.T) {
	cases := []struct {
		pattern string
		rel     string
		isDir   bool
		want    bool
	}{
		{"**/foo", "a/b/foo", false, true},
		{"a/**/b", "a/b", false, true},
		{"a/**/b", "a/x/y/b", false, true},
		{"abc/**", "abc/x/y", false, true},
		{"doc/*.txt", "doc/x.txt", false, true},
		{"doc/*.txt", "doc/sub/x.txt", false, false},
		{"*.py[cod]", "x.pyc", false, true},
		{"cmake-build-*/", "cmake-build-debug", true, true},
		{"cmake-build-*/", "cmake-build-debug", false, false},
		{"\\#hash", "#hash", false, true},
		{"文档/*.txt", "文档/说明.txt", false, true},
	}
	for _, c := range cases {
		rule, ok, err := parseIgnoreRule(c.pattern, false)
		if !ok || err != nil {
			t.Fatalf("%q failed to parse: %v", c.pattern, err)
		}
		if got := rule.match(c.rel, filepath.Base(c.rel), c.isDir); got != c.want {
			t.Errorf("%q vs %q (dir=%v) = %v, want %v", c.pattern, c.rel, c.isDir, got, c.want)
		}
	}
}

func TestFilterReviewRegressions(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".gitignore":                         "vendor-repos/\n",
		"build/sub/deep/a.json":              "x",
		"build/sub/deep/a.bin":               "x",
		"文档/说明.txt":                          "x",
		"文档/其他.md":                           "x",
		"vendor-repos/lib/.git/HEAD":         "nested repo under an ignored dir",
		"vendor-repos/lib/code.go":           "x",
		"vendor-repos/keep.txt":              "kept by keep rule",
		"vendor-repos/junk.txt":              "x",
		"wt/.git":                            "gitdir: ../main-gitdir/worktrees/wt\n",
		"wt/local.txt":                       "excluded by the worktree's info/exclude",
		"wt/code.go":                         "x",
		"main-gitdir/worktrees/wt/commondir": "../..\n",
		"main-gitdir/info/exclude":           "local.txt\n",
	})
	filter := mustFilter(t, testRules(true, true, []string{"文档/*.txt"}, []string{"build/**/*.json", "vendor-repos/keep.txt"}))
	got := strings.Join(walkWithFilter(t, root, filter), ",")
	for _, want := range []string{"build/sub/deep/a.json", "vendor-repos/lib/code.go", "vendor-repos/keep.txt", "wt/code.go", "文档/其他.md"} {
		if !strings.Contains(got, want) {
			t.Errorf("%s should be snapshotted, got %s", want, got)
		}
	}
	for _, unwanted := range []string{"build/sub/deep/a.bin", "vendor-repos/junk.txt", "wt/local.txt", "文档/说明.txt"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("%s should not be snapshotted, got %s", unwanted, got)
		}
	}
}

// .gitignore 在一轮里被改：同一个 Filter 的判定冻结。
func TestFilterFreezesGitignorePerInstance(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{".gitignore": "*.tmp\n", "a.tmp": "x", "b.txt": "x"})
	filter := mustFilter(t, DefaultRules())
	if got := strings.Join(walkWithFilter(t, root, filter), ","); got != ".gitignore,b.txt" {
		t.Fatalf("first walk: %s", got)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("*.txt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(walkWithFilter(t, root, filter), ","); got != ".gitignore,b.txt" {
		t.Fatalf("rules must stay frozen for the same filter, got %s", got)
	}
	if got := strings.Join(walkWithFilter(t, root, mustFilter(t, DefaultRules())), ","); got != ".gitignore,a.tmp" {
		t.Fatalf("a new filter reads the new .gitignore, got %s", got)
	}
}

func TestFilterSkipEdgeCases(t *testing.T) {
	root := t.TempDir()
	filter := mustFilter(t, DefaultRules())
	if filter.Skip(root, "", true) || filter.Skip(root, ".", true) {
		t.Fatal("the root itself is never skipped")
	}
	for _, rel := range []string{"../outside.txt", "..", filepath.Join(root, "abs.txt")} {
		if !filter.Skip(root, rel, false) {
			t.Fatalf("%q escapes the root and must be skipped", rel)
		}
	}
	// 版本库内部目录不分大小写；.git 指针文件也跳过。
	if !filter.Skip(root, "sub/.GIT", true) || !filter.Skip(root, "wt/.git", false) || !filter.Skip(root, ".vantaloom", true) {
		t.Fatal("always-skipped dirs and the .git pointer file must be skipped")
	}
	if !filter.Skip(root, "src/.git", true) {
		t.Fatal(".git dirs are skipped at any depth")
	}
	if filter.MaxFileBytes() != 8*1024*1024 {
		t.Fatalf("default max file bytes = %d", filter.MaxFileBytes())
	}
}

// .git 是文件却没有 gitdir: 行：如实报错，而不是悄悄少读 info/exclude。
func TestFilterReportsMalformedGitFile(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"repo/.git": "garbage\n", "repo/a.txt": "x"})
	filter := mustFilter(t, DefaultRules())
	_ = filter.Skip(root, "repo/a.txt", false)
	if err := filter.Err(); err == nil || !strings.Contains(err.Error(), "gitdir") {
		t.Fatalf("malformed .git file must surface as Err(), got %v", err)
	}
}
