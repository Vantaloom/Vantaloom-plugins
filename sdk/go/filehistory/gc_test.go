package filehistory

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func ageObject(t *testing.T, store *ObjectStore, sha string, age time.Duration) {
	t.Helper()
	path, _ := store.objectPath(sha)
	old := time.Now().Add(-age)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

func TestGCRemovesOnlyOldUnreferencedObjects(t *testing.T) {
	store := newStore(t)
	referencedOld, _ := store.Put([]byte("referenced, old"))
	unreferencedOld, _ := store.Put([]byte("unreferenced, old"))
	unreferencedFresh, _ := store.Put([]byte("unreferenced, fresh"))
	ageObject(t, store, referencedOld, 48*time.Hour)
	ageObject(t, store, unreferencedOld, 48*time.Hour)
	oldTemp := filepath.Join(store.Root(), "sha256", "ab", ".obj-old.tmp")
	freshTemp := filepath.Join(store.Root(), "sha256", "ab", ".obj-fresh.tmp")
	_ = os.MkdirAll(filepath.Dir(oldTemp), 0o755)
	_ = os.WriteFile(oldTemp, []byte("partial"), 0o644)
	_ = os.WriteFile(freshTemp, []byte("in flight"), 0o644)
	old := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(oldTemp, old, old)

	result, err := GC(store, func() (map[string]bool, error) {
		return map[string]bool{referencedOld: true}, nil
	}, DefaultGCGrace)
	if err != nil {
		t.Fatal(err)
	}
	if result.Objects != 1 || result.TempFiles != 1 || result.Bytes <= 0 {
		t.Fatalf("expected one object and one temp file removed: %+v", result)
	}
	for sha, want := range map[string]bool{referencedOld: true, unreferencedOld: false, unreferencedFresh: true} {
		if ok, _ := store.Has(sha); ok != want {
			t.Errorf("object %s present = %v, want %v", sha[:8], ok, want)
		}
	}
	if _, err := os.Stat(oldTemp); !os.IsNotExist(err) {
		t.Error("an old temp file must be removed")
	}
	if _, err := os.Stat(freshTemp); err != nil {
		t.Error("a fresh temp file (a write in flight) must be kept")
	}
}

// 引用集合构建不出来、是 nil、或者键不是 sha256（比如传成了引用串）：一个都不删。
func TestGCFailsClosed(t *testing.T) {
	store := newStore(t)
	sha, _ := store.Put([]byte("precious"))
	ageObject(t, store, sha, 72*time.Hour)
	sources := map[string]func() (map[string]bool, error){
		"error":         func() (map[string]bool, error) { return nil, errors.New("ledger unreadable") },
		"nil map":       func() (map[string]bool, error) { return nil, nil },
		"refs not shas": func() (map[string]bool, error) { return map[string]bool{ObjectRefForSHA(sha): true}, nil },
	}
	for name, source := range sources {
		result, err := GC(store, source, DefaultGCGrace)
		if err == nil || result.Objects != 0 {
			t.Fatalf("%s: GC must refuse: %+v %v", name, result, err)
		}
		if ok, _ := store.Has(sha); !ok {
			t.Fatalf("%s: nothing may be deleted", name)
		}
	}
	if _, err := GC(store, nil, DefaultGCGrace); err == nil {
		t.Fatal("no reference source must fail")
	}
	if _, err := GC(store, func() (map[string]bool, error) { return map[string]bool{}, nil }, 0); err == nil {
		t.Fatal("a non-positive grace must fail")
	}
	if ok, _ := store.Has(sha); !ok {
		t.Fatal("nothing may be deleted")
	}
}

// 引用集合从账本 + 扫描索引收集：两处引用的对象都留下。
func TestGCWithLedgerAndIndexReferences(t *testing.T) {
	store := newStore(t)
	dir := t.TempDir()
	ledger, err := OpenLedger(filepath.Join(dir, "mutations.jsonl"), store)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := ledger.SnapshotContent([]byte("before"), true)
	after, _ := ledger.SnapshotContent([]byte("after"), true)
	if err := ledger.Append(&MutationRecord{Changes: []MutationChange{{Path: "/x", Before: before, After: after}}}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeTree(t, root, map[string]string{"baseline.txt": "baseline"})
	scanner, _ := NewScanner(store, mustFilter(t, DefaultRules()))
	indexPath := filepath.Join(dir, "tree-state", IndexFileName(root))
	if _, err := scanner.ScanRoot(t.Context(), root, indexPath); err != nil {
		t.Fatal(err)
	}
	orphan, _ := store.Put([]byte("orphan"))
	for _, sha := range []string{before.SHA256, after.SHA256, shaOf([]byte("baseline")), orphan} {
		ageObject(t, store, sha, 48*time.Hour)
	}
	result, err := GC(store, func() (map[string]bool, error) {
		refs := map[string]bool{}
		if err := ledger.CollectObjectSHAs(refs); err != nil {
			return nil, err
		}
		if err := ReadIndexObjectSHAs(indexPath, refs); err != nil {
			return nil, err
		}
		return refs, nil
	}, DefaultGCGrace)
	if err != nil || result.Objects != 1 {
		t.Fatalf("only the orphan should go: %+v %v", result, err)
	}
	if ok, _ := store.Has(orphan); ok {
		t.Fatal("orphan survived")
	}
	for _, sha := range []string{before.SHA256, after.SHA256, shaOf([]byte("baseline"))} {
		if ok, _ := store.Has(sha); !ok {
			t.Fatalf("referenced object %s was collected", sha[:8])
		}
	}
}
