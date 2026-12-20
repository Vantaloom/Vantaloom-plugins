package filehistory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type scanFixture struct {
	store   *ObjectStore
	scanner *Scanner
	index   string
	root    string
}

func newScanFixture(t *testing.T, rules *Rules) *scanFixture {
	t.Helper()
	store := newStore(t)
	scanner, err := NewScanner(store, mustFilter(t, rules))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	return &scanFixture{store: store, scanner: scanner, root: root, index: filepath.Join(t.TempDir(), "tree-state", IndexFileName(root))}
}

func (f *scanFixture) write(t *testing.T, rel string, content string) string {
	t.Helper()
	path := filepath.Join(f.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func (f *scanFixture) scan(t *testing.T) *Tree {
	t.Helper()
	tree, err := f.scanner.ScanRoot(t.Context(), f.root, f.index)
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func (f *scanFixture) diff(t *testing.T, before, after *Tree) map[string]MutationChange {
	t.Helper()
	changes, err := f.scanner.DiffTrees(before, after)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]MutationChange{}
	for _, change := range changes {
		byPath[change.Path] = change
	}
	return byPath
}

// 两次扫描夹着一组文件操作：改了的、删了的 Before 内容可还原，新建的可删，内部目录不进扫描。
func TestWorkspaceScanDetectsChanges(t *testing.T) {
	f := newScanFixture(t, DefaultRules())
	existing := f.write(t, "existing.txt", "v1")
	doomed := f.write(t, "sub/doomed.txt", "bye")
	f.write(t, ".vantaloom/internal.txt", "ignore me")

	before := f.scan(t)
	if before.Capped {
		t.Fatal("tiny workspace must not be capped")
	}
	for key := range before.Files {
		if strings.Contains(key, ".vantaloom") {
			t.Fatalf(".vantaloom content leaked into the scan: %s", key)
		}
	}

	f.write(t, "existing.txt", "v2-changed")
	if err := os.Remove(doomed); err != nil {
		t.Fatal(err)
	}
	created := f.write(t, "created.txt", "fresh")

	after := f.scan(t)
	byPath := f.diff(t, before, after)
	if len(byPath) != 3 {
		t.Fatalf("got %d changes, want 3: %+v", len(byPath), byPath)
	}
	mod := byPath[existing]
	if mod.Kind != "modified" || mod.MachineID != LocalMachineID {
		t.Fatalf("modified change missing/wrong: %+v", mod)
	}
	if data, err := f.store.ReadSnapshot(mod.Before); err != nil || string(data) != "v1" {
		t.Fatalf("modified Before = %q err=%v, want v1", data, err)
	}
	if mod.Diff == "" || mod.Additions != 1 || mod.Deletions != 1 || !strings.HasPrefix(mod.Diff, "--- a/existing.txt") {
		t.Fatalf("small change sets carry diff text: %+v", mod)
	}
	del := byPath[doomed]
	if del.Kind != "deleted" || del.After.Exists {
		t.Fatalf("deleted change missing/wrong: %+v", del)
	}
	if data, err := f.store.ReadSnapshot(del.Before); err != nil || string(data) != "bye" {
		t.Fatalf("deleted Before = %q err=%v, want bye", data, err)
	}
	cre := byPath[created]
	if cre.Kind != "created" || cre.Before.Exists || cre.After.SHA256 == "" {
		t.Fatalf("created change missing/wrong: %+v", cre)
	}
}

// 没变的文件（早于索引保存时刻）下一次扫描直接信任索引；没变的工作区 diff 为空。
func TestWorkspaceScanIndexReuse(t *testing.T) {
	f := newScanFixture(t, DefaultRules())
	path := f.write(t, "stable.txt", "same")
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	first := f.scan(t)
	// 偷偷改掉内容但保持 size+mtime：被信任的条目不重读——证明索引真的被用上了。
	if err := os.WriteFile(path, []byte("SAME"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	second := f.scan(t)
	if changes := f.diff(t, first, second); len(changes) != 0 {
		t.Fatalf("unchanged (by stat) workspace produced a diff: %+v", changes)
	}
	key := comparePath("stable.txt")
	if first.Files[key].SHA == "" || first.Files[key].SHA != second.Files[key].SHA || first.Files[key].SHA != shaOf([]byte("same")) {
		t.Fatalf("sha must come from the index: %q vs %q", first.Files[key].SHA, second.Files[key].SHA)
	}
}

// mtime 落在索引保存时刻的宽限窗口里：不信任，重读。
func TestWorkspaceScanDistrustsRecentMtime(t *testing.T) {
	f := newScanFixture(t, DefaultRules())
	path := f.write(t, "hot.txt", "one")
	first := f.scan(t)
	if err := os.WriteFile(path, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(0, first.Files[comparePath("hot.txt")].MtimeNs)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	second := f.scan(t)
	if second.Files[comparePath("hot.txt")].SHA != shaOf([]byte("two")) {
		t.Fatal("a file written within the slack window must be re-read")
	}
}

// 超过单文件上限的文件：能发现（stat 级条目），但没有内容 sha / 对象，Before 不可还原。
func TestWorkspaceScanOversizeFile(t *testing.T) {
	rules := DefaultRules()
	rules.Settings.MaxFileMB = 1
	f := newScanFixture(t, rules)
	huge := make([]byte, 1024*1024+1)
	path := f.write(t, "huge.bin", string(huge))

	before := f.scan(t)
	entry := before.Files[comparePath("huge.bin")]
	if entry.SHA != "" || entry.ObjectRef != "" || entry.Size != int64(len(huge)) {
		t.Fatalf("oversize entry must be stat-only, got %+v", entry)
	}
	huge[0] = 1
	huge = append(huge, 2)
	if err := os.WriteFile(path, huge, 0o644); err != nil {
		t.Fatal(err)
	}
	after := f.scan(t)
	changes := f.diff(t, before, after)
	if len(changes) != 1 {
		t.Fatalf("got %d changes, want 1", len(changes))
	}
	if change := changes[path]; change.Before.ObjectRef != "" || change.Diff != "" {
		t.Fatalf("oversize Before must not claim restorable content: %+v", change)
	}
}

// 目录也记：新建的（含空目录）、删掉的目录都报；不记目录的旧树不产生目录改动。
func TestWorkspaceScanRecordsDirectoryChanges(t *testing.T) {
	f := newScanFixture(t, DefaultRules())
	oldDir := filepath.Join(f.root, "olddir")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}
	before := f.scan(t)
	if !before.HasDirs {
		t.Fatal("scanned tree must be marked HasDirs")
	}
	newSub := filepath.Join(f.root, "newdir", "sub")
	inner := f.write(t, "newdir/sub/inner.txt", "hi")
	emptyDir := filepath.Join(f.root, "emptydir")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(oldDir); err != nil {
		t.Fatal(err)
	}
	after := f.scan(t)
	byPath := f.diff(t, before, after)
	for _, created := range []string{filepath.Join(f.root, "newdir"), newSub, emptyDir} {
		change, ok := byPath[created]
		if !ok || change.Kind != "created" || !change.After.IsDir || change.Before.Exists {
			t.Fatalf("created dir %s missing/wrong: %+v", created, change)
		}
	}
	if change, ok := byPath[oldDir]; !ok || change.Kind != "deleted" || !change.Before.IsDir || change.After.Exists {
		t.Fatalf("deleted dir change missing/wrong: %+v", change)
	}
	if change, ok := byPath[inner]; !ok || change.Kind != "created" || change.After.IsDir {
		t.Fatalf("inner file change missing/wrong: %+v", change)
	}

	noDirs := &Tree{Root: before.Root, Files: map[string]TreeEntry{}, HasDirs: false}
	for key, entry := range before.Files {
		if !entry.IsDir {
			noDirs.Files[key] = entry
		}
	}
	for _, change := range f.diff(t, noDirs, after) {
		if change.Before.IsDir || change.After.IsDir {
			t.Fatalf("a tree without dir entries must not yield dir changes: %+v", change)
		}
	}
}

// 文件 ↔ 目录的类型翻转报成 modified。
func TestWorkspaceScanTypeFlip(t *testing.T) {
	f := newScanFixture(t, DefaultRules())
	path := f.write(t, "thing", "a file")
	before := f.scan(t)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	f.write(t, "thing/inside.txt", "now a dir")
	after := f.scan(t)
	change := f.diff(t, before, after)[path]
	if change.Kind != "modified" || change.Before.IsDir || !change.After.IsDir {
		t.Fatalf("type flip must be reported as modified file→dir: %+v", change)
	}
}

// 开始扫描收了、结束扫描没收、文件却还在磁盘上（结束时被排除 / 封顶）：不是删除。
func TestWorkspaceScanExcludedAtEndIsNotADeletion(t *testing.T) {
	f := newScanFixture(t, DefaultRules())
	f.write(t, "app.log", "log")
	gone := f.write(t, "gone.txt", "bye")
	before := f.scan(t)

	rules := DefaultRules()
	rules.Settings.ExtraExcludes = []string{"*.log"}
	endScanner, err := NewScanner(f.store, mustFilter(t, rules))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	after, err := endScanner.ScanRoot(t.Context(), f.root, f.index)
	if err != nil {
		t.Fatal(err)
	}
	changes := f.diff(t, before, after)
	if len(changes) != 1 || changes[gone].Kind != "deleted" {
		t.Fatalf("only the really deleted file is a deletion: %+v", changes)
	}
}

func TestWorkspaceScanCaps(t *testing.T) {
	f := newScanFixture(t, DefaultRules())
	for _, name := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
		f.write(t, name, strings.Repeat(name, 100))
	}
	f.scanner.maxEntries = 2
	if tree := f.scan(t); !tree.Capped || len(tree.Files) != 2 {
		t.Fatalf("entry cap: capped=%v files=%d", tree.Capped, len(tree.Files))
	}
	f.scanner.maxEntries = scanMaxEntries
	f.scanner.maxTotalBytes = 1000 // 每个文件 500 字节：存两个，其余只有 sha
	_ = os.Remove(f.index)
	tree := f.scan(t)
	stored, shaOnly := 0, 0
	for _, entry := range tree.Files {
		switch {
		case entry.ObjectRef != "":
			stored++
		case entry.SHA != "":
			shaOnly++
		}
	}
	if !tree.Capped || stored != 2 || shaOnly != 2 {
		t.Fatalf("total-bytes cap: capped=%v stored=%d shaOnly=%d", tree.Capped, stored, shaOnly)
	}
}

func TestWorkspaceScanRootAndIndexErrors(t *testing.T) {
	f := newScanFixture(t, DefaultRules())
	missing := filepath.Join(f.root, "does-not-exist")
	tree, err := f.scanner.ScanRoot(t.Context(), missing, filepath.Join(t.TempDir(), "x.json"))
	if err != nil || len(tree.Files) != 0 {
		t.Fatalf("a missing root yields an empty tree: %v", err)
	}
	if _, err := f.scanner.ScanRoot(t.Context(), "relative", f.index); err == nil {
		t.Fatal("a relative root must fail")
	}
	file := f.write(t, "plain.txt", "x")
	if _, err := f.scanner.ScanRoot(t.Context(), file, f.index); err == nil {
		t.Fatal("a file root must fail")
	}
	if err := os.MkdirAll(filepath.Dir(f.index), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.index, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := f.scanner.ScanRoot(t.Context(), f.root, f.index); err == nil || !strings.Contains(err.Error(), "corrupt") {
		t.Fatalf("a corrupt index must fail loudly: %v", err)
	}
	_ = os.Remove(f.index)
	other := t.TempDir()
	otherIndex := filepath.Join(t.TempDir(), "other.json")
	if _, err := f.scanner.ScanRoot(t.Context(), other, otherIndex); err != nil {
		t.Fatal(err)
	}
	if _, err := f.scanner.ScanRoot(t.Context(), f.root, otherIndex); err == nil {
		t.Fatal("an index that belongs to another root must fail")
	}
	if _, err := NewScanner(nil, mustFilter(t, DefaultRules())); err == nil {
		t.Fatal("NewScanner without a store must fail")
	}
	if _, err := NewScanner(f.store, nil); err == nil {
		t.Fatal("NewScanner without a filter must fail")
	}
}

// 一轮自己的逐工具记录完全解释了的改动去掉；工具解释不了的保留。
func TestFilterRunDiffChanges(t *testing.T) {
	explained := MutationChange{
		MachineID: "local", Path: `C:\ws\tool-edited.txt`, Kind: "modified",
		Before: FileSnapshot{Exists: true, SHA256: "aaa"},
		After:  FileSnapshot{Exists: true, SHA256: "bbb"},
	}
	shellMade := MutationChange{
		MachineID: "local", Path: `C:\ws\script-output.txt`, Kind: "created",
		Before: FileSnapshot{Exists: false},
		After:  FileSnapshot{Exists: true, SHA256: "ccc"},
	}
	preTouched := MutationChange{
		MachineID: "local", Path: `C:\ws\pre-touched.txt`, Kind: "modified",
		Before: FileSnapshot{Exists: true, SHA256: "run-start"},
		After:  FileSnapshot{Exists: true, SHA256: "final"},
	}
	runMutations := []MutationRecord{{
		RunID: "run-1",
		Changes: []MutationChange{{
			MachineID: "", Path: `C:\ws\tool-edited.txt`,
			Before: FileSnapshot{Exists: true, SHA256: "aaa"},
			After:  FileSnapshot{Exists: true, SHA256: "bbb"},
		}, {
			// 工具只看到了 run 中途的状态（之前被 shell 命令改过）：Before 对不上 run 开始，保留。
			MachineID: "local", Path: `C:\ws\pre-touched.txt`,
			Before: FileSnapshot{Exists: true, SHA256: "mid-run"},
			After:  FileSnapshot{Exists: true, SHA256: "final"},
		}},
	}}
	kept := FilterRunDiffChanges([]MutationChange{explained, shellMade, preTouched}, runMutations)
	if len(kept) != 2 {
		t.Fatalf("kept %d changes, want 2: %+v", len(kept), kept)
	}
	for _, change := range kept {
		if change.Path == explained.Path {
			t.Fatal("a fully explained change must be filtered out")
		}
	}
}

func TestMutationEffectiveTimeAndRunDiffRecord(t *testing.T) {
	created := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	started := created.Add(-10 * time.Minute)
	if got := MutationEffectiveTime(MutationRecord{CreatedAt: created}); !got.Equal(created) {
		t.Fatalf("no RunStartedAt: got %v", got)
	}
	if got := MutationEffectiveTime(MutationRecord{CreatedAt: created, RunStartedAt: &started}); !got.Equal(started) {
		t.Fatalf("with RunStartedAt: got %v", got)
	}
	zero := time.Time{}
	if got := MutationEffectiveTime(MutationRecord{CreatedAt: created, RunStartedAt: &zero}); !got.Equal(created) {
		t.Fatalf("zero RunStartedAt must use CreatedAt: got %v", got)
	}
	record := BuildRunDiffRecord("run-9", started, true, []MutationChange{{Path: "/x"}})
	if record.ToolName != WorkspaceToolName || record.Operation != RunDiffOperation || record.Status != "done" ||
		record.Schema != mutationSchema || !record.RunStartedAt.Equal(started) || record.Arguments["capped"] != true ||
		!mutationIDPattern.MatchString(record.ID) {
		t.Fatalf("run-diff record = %+v", record)
	}
	if plain := BuildRunDiffRecord("run-9", started, false, nil); plain.Arguments != nil {
		t.Fatal("uncapped run-diff carries no arguments")
	}
}
