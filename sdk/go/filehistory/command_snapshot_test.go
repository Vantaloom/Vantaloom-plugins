package filehistory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommandIsEditClass(t *testing.T) {
	editClass := []string{
		"echo hello > note.txt",
		"printf 'x' >> a.txt",
		"cat <<EOF > file.txt",
		"type a.txt > b.txt",
		`echo hi > "my file.txt"`,
		"sed -i 's/a/b/' f.txt",
		"sed --in-place s/a/b/ f",
		"perl -pi -e 's/a/b/' f.txt",
		"gawk -i inplace '{print}' f.txt",
		"patch -p1 < fix.diff",
		"dd if=/dev/zero of=out.bin bs=1 count=1",
		"truncate -s 0 f.log",
		"ls | tee out.txt",
		"Set-Content -Path a.txt -Value x",
		"Add-Content a.txt x",
		"Get-Process | Out-File p.txt",
		"New-Item -ItemType File a.txt",
		"[IO.File]::WriteAllText('a.txt','x')",
		"Get-Service | Export-Csv s.csv",
		"cp a.txt b.txt",
		"mv old.txt new.txt",
		"copy a.txt b.txt",
		"move a.txt b.txt",
		"cp -f a.txt b.txt",
	}
	notEditClass := []string{
		"",
		"   ",
		"go version > gen.txt",
		"npm run build > log.txt",
		"python gen.py > out.txt",
		"git diff > x.patch",
		"bash -c 'echo x > a.txt'",
		"make > log.txt",
		"echo hi > /dev/null",
		"echo hi > nul",
		"echo hi > $null",
		"echo hi",
		"cat file.txt",
		"ls -la",
		"sedately run",
		"cp -r src dst",
		"cp *.txt dir.txt",
		"cp a.txt b.txt c.txt",
		"cp a.txt dir/",
		"cp a.txt dir",
		"xcopy a.txt b.txt",
		"robocopy src dst file.txt",
		"mv a.txt",
		"mv old.go new.go", // 整词 go 撞上构建工具排除（旧版正则如此，宁可漏报）
	}
	for _, command := range editClass {
		if !CommandIsEditClass(command) {
			t.Errorf("%q should be edit-class", command)
		}
	}
	for _, command := range notEditClass {
		if CommandIsEditClass(command) {
			t.Errorf("%q should not be edit-class", command)
		}
	}
}

func TestCommandSnapshotDiff(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"keep.txt":                "same",
		"edit.txt":                "old\n",
		"gone.txt":                "bye\n",
		"node_modules/pkg/a.js":   "ignored",
		"sub/deeper/unchanged.md": "x",
	})
	filter := mustFilter(t, DefaultRules())
	before, err := SnapshotRoot(t.Context(), root, filter, DefaultCommandSnapshotMaxFiles)
	if err != nil {
		t.Fatal(err)
	}
	if before.Capped || len(before.Files) != 4 {
		t.Fatalf("before snapshot: capped=%v files=%d", before.Capped, len(before.Files))
	}
	writeTree(t, root, map[string]string{"edit.txt": "new\n", "note.txt": "hello\n", "node_modules/pkg/a.js": "changed"})
	if err := os.Remove(filepath.Join(root, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	after, err := SnapshotRoot(t.Context(), root, filter, DefaultCommandSnapshotMaxFiles)
	if err != nil {
		t.Fatal(err)
	}

	store := newStore(t)
	ledger, err := OpenLedger(filepath.Join(t.TempDir(), "mutations.jsonl"), store)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := DiffSnapshots(ledger, before, after, SnapshotDiffOptions{SaveContent: true})
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]MutationChange{}
	for _, change := range changes {
		byName[filepath.Base(change.Path)] = change
	}
	if len(changes) != 3 {
		t.Fatalf("want 3 changes (edit, note, gone), got %+v", changes)
	}
	note := byName["note.txt"]
	if note.Kind != "created" || note.Additions != 1 || !strings.Contains(note.Diff, "+hello") || !strings.HasPrefix(note.Diff, "--- a/note.txt") {
		t.Fatalf("created change: %+v", note)
	}
	edit := byName["edit.txt"]
	if edit.Kind != "modified" || edit.MachineID != LocalMachineID || edit.Before.Mode == 0 || edit.After.ModifiedAt.IsZero() {
		t.Fatalf("modified change: %+v", edit)
	}
	if data, err := store.ReadSnapshot(edit.Before); err != nil || string(data) != "old\n" {
		t.Fatalf("before content must be saved: %q %v", data, err)
	}
	if gone := byName["gone.txt"]; gone.Kind != "deleted" || gone.Deletions != 1 || gone.After.Exists {
		t.Fatalf("deleted change: %+v", gone)
	}

	unsaved, err := DiffSnapshots(ledger, before, after, SnapshotDiffOptions{
		MachineID:   "box-2",
		DisplayName: func(path string) string { return "ws/" + filepath.Base(path) },
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range unsaved {
		if change.MachineID != "box-2" || !strings.HasPrefix(change.Diff, "--- a/ws/") {
			t.Fatalf("options not applied: %+v", change)
		}
		if change.Before.Exists && (!change.Before.Unsaved || change.Before.ObjectRef != "" || change.Before.SHA256 == "") {
			t.Fatalf("SaveContent=false must record fingerprints only: %+v", change.Before)
		}
	}
}

func TestCommandSnapshotLimits(t *testing.T) {
	root := t.TempDir()
	rules := DefaultRules()
	rules.Settings.MaxFileMB = 1
	writeTree(t, root, map[string]string{
		"a.txt":   "a",
		"b.txt":   "b",
		"c.txt":   "c",
		"big.bin": strings.Repeat("x", 1024*1024+1),
	})
	filter := mustFilter(t, rules)
	snapshot, err := SnapshotRoot(t.Context(), root, filter, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := snapshot.Files[comparePath("big.bin")]; ok || snapshot.Capped || len(snapshot.Files) != 3 {
		t.Fatalf("over-limit files are left out (not capped): %+v", snapshot)
	}
	capped, err := SnapshotRoot(t.Context(), root, filter, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !capped.Capped || len(capped.Files) != 2 {
		t.Fatalf("file cap: capped=%v files=%d", capped.Capped, len(capped.Files))
	}
	if _, err := SnapshotRoot(t.Context(), root, nil, 10); err == nil {
		t.Fatal("nil filter must fail")
	}
	if _, err := SnapshotRoot(t.Context(), root, filter, 0); err == nil {
		t.Fatal("non-positive maxFiles must fail")
	}
	other, _ := SnapshotRoot(t.Context(), t.TempDir(), filter, 10)
	store := newStore(t)
	ledger, _ := OpenLedger(filepath.Join(t.TempDir(), "m.jsonl"), store)
	if _, err := DiffSnapshots(ledger, snapshot, other, SnapshotDiffOptions{}); err == nil {
		t.Fatal("snapshots of different roots must not be diffed")
	}
}
