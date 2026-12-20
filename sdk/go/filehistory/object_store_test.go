package filehistory

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func newStore(t *testing.T) *ObjectStore {
	t.Helper()
	store, err := OpenObjectStore(filepath.Join(t.TempDir(), "objects"))
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func shaOf(data []byte) string { return sha256Hex(data) }

// putRaw 绕过 Put 直接往仓里放一个文件（模拟原样存的对象 / 损坏的对象）。
func putRaw(t *testing.T, store *ObjectStore, name string, stored []byte) string {
	t.Helper()
	path := filepath.Join(store.Root(), "sha256", name[:2], name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, stored, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// 写进去的对象：能压的压缩存放（磁盘上小得多、以标记开头），名字还是原始内容的 sha256，读回来逐字节
// 相同；太小的、压不动的原样存；内容自己以标记开头的也读得回来。
func TestObjectsAreStoredCompressedAndReadBackExactly(t *testing.T) {
	store := newStore(t)
	text := []byte(strings.Repeat("func handler(w http.ResponseWriter, r *http.Request) { // 一行很像源码的内容\n", 400))
	random := make([]byte, 64*1024)
	_, _ = rand.Read(random)
	small := []byte("一小段内容")
	tricky := append(append([]byte{}, objectCodecMagic...), []byte(strings.Repeat("内容自己以标记开头", 300))...)
	trickySmall := append(append([]byte{}, objectCodecMagic...), []byte("短")...)

	for name, c := range map[string]struct {
		data       []byte
		compressed bool
	}{
		"text":                    {text, true},
		"random (incompressible)": {random, false},
		"small":                   {small, false},
		"starts with magic":       {tricky, true},
		"small, starts w/ magic":  {trickySmall, true},
	} {
		sha, err := store.Put(c.data)
		if err != nil {
			t.Fatalf("%s: put: %v", name, err)
		}
		if sha != shaOf(c.data) {
			t.Fatalf("%s: the name must be the sha256 of the raw content", name)
		}
		path, _ := store.objectPath(sha)
		stored, _ := os.ReadFile(path)
		if got := bytes.HasPrefix(stored, objectCodecMagic) && !bytes.Equal(stored, c.data); got != c.compressed {
			t.Fatalf("%s: compressed = %v, want %v (disk %d bytes, raw %d)", name, got, c.compressed, len(stored), len(c.data))
		}
		back, err := store.Get(sha)
		if err != nil || !bytes.Equal(back, c.data) {
			t.Fatalf("%s: read back must be byte-identical (err=%v, %d bytes)", name, err, len(back))
		}
	}
	sha, _ := store.Put(text)
	path, _ := store.objectPath(sha)
	if info, _ := os.Stat(path); info.Size() > int64(len(text))/5 {
		t.Fatalf("highly repetitive text should shrink below a fifth: %d / %d", info.Size(), len(text))
	}
}

// 原样存的对象照常读；恰好以标记开头、又不是压缩帧的，按名字核对后原样返回；真坏了的（解不开、
// 名字也对不上）报错而不是把乱码当内容。
func TestRawObjectsStillRead(t *testing.T) {
	store := newStore(t)
	plain := []byte(strings.Repeat("原样存的对象\n", 200))
	putRaw(t, store, shaOf(plain), plain)
	if back, err := store.Get(shaOf(plain)); err != nil || !bytes.Equal(back, plain) {
		t.Fatalf("raw objects must read as-is: %v", err)
	}
	lookalike := append(append([]byte{}, objectCodecMagic...), []byte("后面不是压缩帧")...)
	putRaw(t, store, shaOf(lookalike), lookalike)
	if back, err := store.Get(shaOf(lookalike)); err != nil || !bytes.Equal(back, lookalike) {
		t.Fatalf("a raw object that happens to start with the magic must be returned as-is: %v", err)
	}
	wrongName := strings.Repeat("ab", 32)
	putRaw(t, store, wrongName, lookalike)
	if _, err := store.Get(wrongName); err == nil {
		t.Fatal("undecodable content whose sha does not match the name must be reported as corrupt")
	}
}

func TestPutRefreshesMtimeOfExistingObject(t *testing.T) {
	store := newStore(t)
	sha, err := store.Put([]byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	path, _ := store.objectPath(sha)
	old := time.Now().Add(-72 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Put([]byte("x")); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if time.Since(info.ModTime()) > time.Hour {
		t.Fatal("re-putting an existing object must refresh its mtime (GC grace relies on it)")
	}
}

func TestObjectStoreBasics(t *testing.T) {
	if _, err := OpenObjectStore("relative/objects"); err == nil {
		t.Fatal("a relative root must be rejected")
	}
	if _, err := OpenObjectStore(""); err == nil {
		t.Fatal("an empty root must be rejected")
	}
	store := newStore(t)
	if _, err := store.Put(make([]byte, maxObjectBytes+1)); !errors.Is(err, ErrObjectTooLarge) {
		t.Fatalf("oversize put: %v", err)
	}
	missing := shaOf([]byte("never stored"))
	if _, err := store.Get(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing object must be ErrNotExist: %v", err)
	}
	if _, err := store.Get("NOT-A-SHA"); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("an invalid sha is a caller error, not a missing object: %v", err)
	}
	if ok, err := store.Has(missing); ok || err != nil {
		t.Fatalf("Has(missing) = %v, %v", ok, err)
	}
	a, _ := store.Put([]byte("a"))
	b, _ := store.Put([]byte(strings.Repeat("b", 4096)))
	if ok, err := store.Has(a); !ok || err != nil {
		t.Fatalf("Has(a) = %v, %v", ok, err)
	}
	// 临时文件残留与不认识的文件不出现在 Walk 里。
	putRaw(t, store, a, []byte("a")) // 覆盖成同样内容
	_ = os.WriteFile(filepath.Join(store.Root(), "sha256", a[:2], ".obj-123.tmp"), []byte("partial"), 0o644)
	_ = os.WriteFile(filepath.Join(store.Root(), "sha256", "README"), []byte("?"), 0o644)
	var seen []string
	if err := store.Walk(func(info ObjectInfo) error {
		seen = append(seen, info.SHA)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{a, b}
	sort.Strings(seen)
	sort.Strings(want)
	if strings.Join(seen, ",") != strings.Join(want, ",") {
		t.Fatalf("walk saw %v, want %v", seen, want)
	}
	stop := errors.New("stop")
	if err := store.Walk(func(ObjectInfo) error { return stop }); !errors.Is(err, stop) {
		t.Fatalf("walk must return the callback error: %v", err)
	}
	if err := store.Remove(a); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(a); err != nil {
		t.Fatalf("remove is idempotent: %v", err)
	}
	if ok, _ := store.Has(a); ok {
		t.Fatal("removed object still present")
	}
}

func TestConcurrentPutOfSameContent(t *testing.T) {
	store := newStore(t)
	data := []byte(strings.Repeat("same content ", 500))
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := store.Put(data); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent put: %v", err)
	}
	if back, err := store.Get(shaOf(data)); err != nil || !bytes.Equal(back, data) {
		t.Fatalf("read back after concurrent put: %v", err)
	}
}

func TestParseObjectRef(t *testing.T) {
	sha := shaOf([]byte("a"))
	for _, ref := range []string{
		"objects/sha256/" + sha[:2] + "/" + sha + "/../x",
		"objects/sha256/zz/" + sha,
		"objects/sha256/" + sha[2:4] + "/" + sha, // 桶与 hash 不符
		"artifacts/log-1.log",
		"../objects/sha256/" + sha[:2] + "/" + sha,
		"",
	} {
		if _, ok := ParseObjectRef(ref); ok {
			t.Fatalf("must not parse as a content ref: %q", ref)
		}
	}
	if got, ok := ParseObjectRef(ObjectRefForSHA(sha)); !ok || got != sha {
		t.Fatal("a valid ref must parse")
	}
	if got, ok := ParseObjectRef(strings.ToUpper("objects/sha256/" + sha[:2] + "/" + sha)); ok || got != "" {
		// 前缀大写不是本格式
		t.Fatal("prefix is case-sensitive")
	}
}

func TestReadSnapshotStates(t *testing.T) {
	store := newStore(t)
	sha, _ := store.Put([]byte("content"))
	if data, err := store.ReadSnapshot(FileSnapshot{Exists: true, SHA256: sha, ObjectRef: ObjectRefForSHA(sha)}); err != nil || string(data) != "content" {
		t.Fatalf("saved snapshot: %q %v", data, err)
	}
	for name, c := range map[string]struct {
		snapshot FileSnapshot
		is       error
	}{
		"not existing": {FileSnapshot{Exists: false}, fs.ErrNotExist},
		"directory":    {FileSnapshot{Exists: true, IsDir: true}, fs.ErrNotExist},
		"unsaved":      {FileSnapshot{Exists: true, SHA256: sha, Unsaved: true}, ErrContentNotSaved},
		"not captured": {FileSnapshot{Exists: true, Size: 10}, ErrContentNotCaptured},
		"collected":    {FileSnapshot{Exists: true, ObjectRef: ObjectRefForSHA(shaOf([]byte("gone")))}, fs.ErrNotExist},
	} {
		if _, err := store.ReadSnapshot(c.snapshot); !errors.Is(err, c.is) {
			t.Errorf("%s: err = %v, want %v", name, err, c.is)
		}
	}
	if _, err := store.ReadSnapshot(FileSnapshot{Exists: true, ObjectRef: "artifacts/x"}); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a malformed ref is an error of its own: %v", err)
	}
}
