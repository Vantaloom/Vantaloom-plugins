package filehistory

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// legacyBuiltinExcludes 是旧版 builtinSnapshotExcludes 的原文（顺序不变）。
var legacyBuiltinExcludes = []string{
	"node_modules/", "bower_components/", "jspm_packages/", ".pnpm/", ".pnpm-store/",
	"**/.yarn/cache/", "**/.yarn/unplugged/", "**/.yarn/install-state.gz", ".npm/",
	".next/", ".nuxt/", ".output/", ".svelte-kit/", ".astro/", ".angular/", ".turbo/",
	".parcel-cache/", ".vite/", ".vercel/", ".netlify/", ".expo/", ".docusaurus/",
	"storybook-static/", ".nyc_output/", ".eslintcache", ".stylelintcache", "*.tsbuildinfo",
	".sass-cache/", ".webpack/", ".rollup.cache/", ".wrangler/", ".vinxi/",
	"dist/", "build/", "out/", "vendor/", "coverage/", ".cache/",
	"__pycache__/", "*.py[cod]", ".pytest_cache/", ".mypy_cache/", ".ruff_cache/",
	".pytype/", ".pyre/", ".tox/", ".nox/", ".venv/", ".hypothesis/", ".ipynb_checkpoints/",
	"*.egg-info/", ".eggs/", "__pypackages__/", ".pdm-build/", "htmlcov/", ".coverage",
	"site-packages/",
	".gradle/", ".kotlin/", "target/", "**/.m2/repository/", "*.class", ".cxx/",
	".externalNativeBuild/", ".bloop/", ".metals/", ".bsp/", ".scala-build/",
	".zig-cache/", "zig-cache/", "zig-out/", "nimcache/",
	"CMakeFiles/", "cmake-build-*/", ".ccls-cache/", ".clangd/", "*.o", "*.obj",
	"*.lo", "*.la", "*.ko", "*.pch", "*.gch",
	".vs/", "*.nupkg",
	"DerivedData/", ".build/", ".swiftpm/", "**/Carthage/Build/", ".dart_tool/", ".pub-cache/",
	".flutter-plugins", ".flutter-plugins-dependencies",
	".stack-work/", "dist-newstyle/", "_build/", ".elixir_ls/", "*.beam", ".cpcache/",
	".shadow-cljs/", "elm-stuff/", "*.hi", "*.dyn_o", "*.dyn_hi",
	".bundle/", ".phpunit.cache/", ".php-cs-fixer.cache",
	".terraform/", ".serverless/", ".aws-sam/", ".pulumi/",
	".godot/",
	".direnv/", ".devenv/", ".DS_Store", "Thumbs.db", "*.swp", "*.swo", "*~", "*.elc",
}

func TestDefaultRulesMatchLegacyTables(t *testing.T) {
	rules := DefaultRules()
	var flat []string
	for _, group := range rules.BuiltinExcludes {
		flat = append(flat, group.Patterns...)
	}
	if !reflect.DeepEqual(flat, legacyBuiltinExcludes) {
		t.Fatalf("builtin excludes drifted from the legacy list:\n got %q\nwant %q", flat, legacyBuiltinExcludes)
	}
	if len(rules.BuiltinExcludes) != 13 {
		t.Fatalf("expected the 13 legacy groups, got %d", len(rules.BuiltinExcludes))
	}
	wantDirs := []string{".git", ".hg", ".svn", ".bzr", "_darcs", ".jj", ".vantaloom"}
	if !reflect.DeepEqual(rules.AlwaysSkippedDirs, wantDirs) {
		t.Fatalf("alwaysSkippedDirs = %q", rules.AlwaysSkippedDirs)
	}
	s := rules.Settings
	if !s.UseBuiltin || !s.UseGitignore || len(s.ExtraExcludes) != 0 || len(s.KeepPatterns) != 0 || s.MaxFileMB != 8 {
		t.Fatalf("default settings = %+v", s)
	}
	// 每次一份独立拷贝。
	rules.BuiltinExcludes[0].Patterns[0] = "mutated/"
	rules.AlwaysSkippedDirs[0] = "mutated"
	if fresh := DefaultRules(); fresh.BuiltinExcludes[0].Patterns[0] != "node_modules/" || fresh.AlwaysSkippedDirs[0] != ".git" {
		t.Fatal("DefaultRules must return an independent copy")
	}
}

func TestLoadRulesSeedsMissingFileWithEmbeddedDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "snapshot-rules.json")
	rules, err := LoadRules(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rules, DefaultRules()) {
		t.Fatal("seeded rules must equal the defaults")
	}
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the rules file must be seeded: %v", err)
	}
	if !bytes.Equal(written, defaultRulesJSON) {
		t.Fatal("the seeded file must be the embedded default byte for byte")
	}
	again, err := LoadRules(path)
	if err != nil || !reflect.DeepEqual(normalizeForCompare(again), normalizeForCompare(DefaultRules())) {
		t.Fatalf("reloading the seeded file: %v", err)
	}
}

func normalizeForCompare(rules *Rules) *Rules { return rules.normalized() }

func TestSaveRulesRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rules.json")
	rules := DefaultRules()
	rules.Settings.UseGitignore = false
	rules.Settings.ExtraExcludes = []string{"assets/gen/", "*.bak"}
	rules.Settings.KeepPatterns = []string{"dist/keep.js"}
	rules.Settings.MaxFileMB = 16
	rules.BuiltinExcludes = append(rules.BuiltinExcludes, RuleGroup{Group: "custom", Patterns: []string{"tmp-*/"}})
	if err := SaveRules(path, rules); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadRules(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded, rules.normalized()) {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", loaded, rules)
	}
	filter := mustFilter(t, loaded)
	if filter.MaxFileBytes() != 16*1024*1024 {
		t.Fatalf("maxFileMB not applied: %d", filter.MaxFileBytes())
	}
	// 清空的列表写成 [] 而不是 null。
	rules.Settings.ExtraExcludes = nil
	if err := SaveRules(path, rules); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), `"extraExcludes": []`) {
		t.Fatalf("empty lists must be written as []:\n%s", data)
	}
}

func TestSaveRulesRejectsInvalidRulesAndNamesThem(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Rules)
		want   string
	}{
		{"bad glob in extra", func(r *Rules) { r.Settings.ExtraExcludes = []string{"ok/", "[z-a].txt"} }, `settings.extraExcludes[1] pattern "[z-a].txt"`},
		{"empty class in keep", func(r *Rules) { r.Settings.KeepPatterns = []string{"[]x"} }, `settings.keepPatterns[0] pattern "[]x"`},
		{"bad glob in builtin group", func(r *Rules) { r.BuiltinExcludes[2].Patterns = append(r.BuiltinExcludes[2].Patterns, "[9-0]") }, `builtinExcludes[group "python"]`},
		{"empty pattern", func(r *Rules) { r.Settings.ExtraExcludes = []string{"  "} }, "empty pattern"},
		{"comment pattern", func(r *Rules) { r.Settings.ExtraExcludes = []string{"#notes"} }, "comment"},
		{"pattern matching nothing", func(r *Rules) { r.Settings.KeepPatterns = []string{"!/"} }, "matches nothing"},
		{"line break", func(r *Rules) { r.Settings.ExtraExcludes = []string{"a\nb"} }, "line break"},
		{"max file 0", func(r *Rules) { r.Settings.MaxFileMB = 0 }, "settings.maxFileMB 0"},
		{"max file too big", func(r *Rules) { r.Settings.MaxFileMB = 65 }, "settings.maxFileMB 65"},
		{"duplicate group", func(r *Rules) { r.BuiltinExcludes = append(r.BuiltinExcludes, RuleGroup{Group: "python"}) }, `duplicate group "python"`},
		{"empty group name", func(r *Rules) { r.BuiltinExcludes[0].Group = " " }, "group name is empty"},
		{"skip dir with slash", func(r *Rules) { r.AlwaysSkippedDirs = append(r.AlwaysSkippedDirs, "a/b") }, `alwaysSkippedDirs[7] "a/b"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "rules.json")
			rules := DefaultRules()
			c.mutate(rules)
			err := SaveRules(path, rules)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("SaveRules error = %v, want it to mention %q", err, c.want)
			}
			if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
				t.Fatal("invalid rules must not be written")
			}
			if _, err := NewFilter(rules); err == nil {
				t.Fatal("NewFilter must reject the same rules")
			}
		})
	}
	if _, err := NewFilter(nil); err == nil {
		t.Fatal("NewFilter(nil) must fail")
	}
}

func TestLoadRulesFailsFastWithoutFallback(t *testing.T) {
	cases := map[string]string{
		"unknown field":  `{"alwaysSkippedDirs":[],"builtinExcludes":[],"settings":{"maxFileMB":8,"useBuiltinn":true}}`,
		"invalid json":   `{"alwaysSkippedDirs":[`,
		"trailing data":  `{"alwaysSkippedDirs":[],"builtinExcludes":[],"settings":{"maxFileMB":8}} {}`,
		"bad pattern":    `{"alwaysSkippedDirs":[],"builtinExcludes":[],"settings":{"maxFileMB":8,"extraExcludes":["[z-a]"]}}`,
		"missing limits": `{"alwaysSkippedDirs":[],"builtinExcludes":[]}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "rules.json")
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			if rules, err := LoadRules(path); err == nil {
				t.Fatalf("LoadRules must fail, got %+v", rules)
			}
			if data, _ := os.ReadFile(path); string(data) != content {
				t.Fatal("a broken rules file must not be overwritten")
			}
		})
	}
	if _, err := LoadRules(""); err == nil {
		t.Fatal("empty path must fail")
	}
}

// 规则数据文件里的设置真的改变过滤结果。
func TestRulesDriveTheFilter(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"node_modules/x/index.js": "x", "src/a.go": "x", "src/a.bak": "x"})
	rules := DefaultRules()
	rules.Settings.ExtraExcludes = []string{"*.bak"}
	if got := strings.Join(walkWithFilter(t, root, mustFilter(t, rules)), ","); got != "src/a.go" {
		t.Fatalf("got %s", got)
	}
	rules.BuiltinExcludes = nil // 用户删光内置清单
	if got := strings.Join(walkWithFilter(t, root, mustFilter(t, rules)), ","); got != "node_modules/x/index.js,src/a.go" {
		t.Fatalf("got %s", got)
	}
}
