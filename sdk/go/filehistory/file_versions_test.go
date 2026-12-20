package filehistory

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestFileVersionsNewestFirstAfterThenBefore(t *testing.T) {
	ledger, _ := newLedger(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "src", "main.go")
	other := filepath.Join(dir, "src", "other.go")
	snap := func(content string) FileSnapshot {
		s, err := ledger.SnapshotContent([]byte(content), true)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	records := []*MutationRecord{
		{ID: "mut-1", CreatedAt: base, Changes: []MutationChange{{MachineID: "", Path: target, Kind: "created", After: snap("v1")}}},
		{ID: "mut-2", CreatedAt: base.Add(time.Minute), Changes: []MutationChange{
			{MachineID: "local", Path: other, Kind: "modified", Before: snap("o1"), After: snap("o2")},
			{MachineID: "local", Path: filepath.ToSlash(target), Kind: "modified", Before: snap("v1"), After: snap("v2"), Additions: 1, Deletions: 1},
		}},
		{ID: "mut-3", CreatedAt: base.Add(2 * time.Minute), Changes: []MutationChange{{MachineID: "box-2", Path: target, Kind: "modified", Before: snap("r1"), After: snap("r2")}}},
		{ID: "mut-4", CreatedAt: base.Add(3 * time.Minute), Changes: []MutationChange{{MachineID: "this-machine", Path: target, Kind: "deleted", Before: snap("v2")}}},
	}
	for _, record := range records {
		if err := ledger.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	versions, err := ledger.FileVersions("", target)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, version := range versions {
		ids = append(ids, version.ID)
	}
	if got := strings.Join(ids, ","); got != "mut-4:before,mut-2:after,mut-2:before,mut-1:after" {
		t.Fatalf("versions = %s", got)
	}
	if v := versions[1]; v.Kind != "modified" || v.Additions != 1 || v.SHA256 != shaOf([]byte("v2")) || v.Size != 2 || v.MachineID != "local" || !v.CreatedAt.Equal(base.Add(time.Minute)) {
		t.Fatalf("version fields: %+v", v)
	}
	remote, err := ledger.FileVersions("box-2", target)
	if err != nil || len(remote) != 2 || remote[0].MutationID != "mut-3" {
		t.Fatalf("machine filter: %+v %v", remote, err)
	}
	if runtime.GOOS == "windows" {
		upper, err := ledger.FileVersions("local", strings.ToUpper(target))
		if err != nil || len(upper) != 4 {
			t.Fatalf("paths compare case-insensitively on windows: %d %v", len(upper), err)
		}
	}
	if _, err := ledger.FileVersions("", "  "); err == nil {
		t.Fatal("an empty path must fail")
	}
	if none, err := ledger.FileVersions("", filepath.Join(dir, "never.go")); err != nil || len(none) != 0 {
		t.Fatalf("unknown file: %+v %v", none, err)
	}
}

func TestVersionContent(t *testing.T) {
	ledger, store := newLedger(t)
	dir := t.TempDir()
	textPath := filepath.Join(dir, "notes.txt")
	binPath := filepath.Join(dir, "blob.dat")
	bigPath := filepath.Join(dir, "big.log")
	gonePath := filepath.Join(dir, "gone.txt")
	snap := func(data []byte, save bool) FileSnapshot {
		s, err := ledger.SnapshotContent(data, save)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	binary := []byte{0x00, 0x01, 0x02, 0xff}
	big := bytes.Repeat([]byte("0123456789abcdef"), (maxVersionContentBytes/16)+10)
	collected := snap([]byte("will be collected"), true)
	record := &MutationRecord{ID: "mut-a", Changes: []MutationChange{
		{Path: textPath, Kind: "created", After: snap([]byte("中文内容\n"), true)},
		{Path: binPath, Kind: "modified", Before: snap([]byte("text before"), true), After: snap(binary, true)},
		{Path: bigPath, Kind: "modified", Before: snap([]byte("secret"), false), After: snap(big, true)},
		{Path: gonePath, Kind: "modified", Before: collected, After: snap([]byte("x"), true)},
	}}
	if err := ledger.Append(record); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(collected.SHA256); err != nil {
		t.Fatal(err)
	}

	text, err := ledger.VersionContent("mut-a", "after", "", textPath)
	if err != nil || text.Encoding != "utf-8" || text.Content != "中文内容\n" || text.Name != "notes.txt" || !strings.HasPrefix(text.MimeType, "text/plain") || text.Truncated {
		t.Fatalf("text version: %+v %v", text, err)
	}
	blob, err := ledger.VersionContent("mut-a", "AFTER", "local", filepath.ToSlash(binPath))
	if err != nil || blob.Encoding != "base64" || blob.Content != base64.StdEncoding.EncodeToString(binary) || blob.Size != 4 {
		t.Fatalf("binary version: %+v %v", blob, err)
	}
	if before, err := ledger.VersionContent("mut-a", "before", "", binPath); err != nil || before.Content != "text before" {
		t.Fatalf("before state: %+v %v", before, err)
	}
	large, err := ledger.VersionContent("mut-a", "after", "", bigPath)
	if err != nil || !large.Truncated || len(large.Content) != maxVersionContentBytes || large.Size != int64(len(big)) {
		t.Fatalf("large version: truncated=%v len=%d size=%d err=%v", large.Truncated, len(large.Content), large.Size, err)
	}

	notExist := []struct {
		name                     string
		id, state, machine, path string
		is                       error
	}{
		{"created file has no before", "mut-a", "before", "", textPath, fs.ErrNotExist},
		{"unsaved content", "mut-a", "before", "", bigPath, ErrContentNotSaved},
		{"collected object", "mut-a", "before", "", gonePath, fs.ErrNotExist},
		{"unknown mutation", "mut-zzz", "after", "", textPath, fs.ErrNotExist},
		{"path not in mutation", "mut-a", "after", "", filepath.Join(dir, "other.txt"), fs.ErrNotExist},
		{"other machine", "mut-a", "after", "box-2", textPath, fs.ErrNotExist},
	}
	for _, c := range notExist {
		if _, err := ledger.VersionContent(c.id, c.state, c.machine, c.path); !errors.Is(err, c.is) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.is)
		}
	}
	for _, bad := range [][4]string{{"", "after", "", textPath}, {"mut-a", "middle", "", textPath}, {"mut-a", "after", "", ""}} {
		if _, err := ledger.VersionContent(bad[0], bad[1], bad[2], bad[3]); err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%v: invalid arguments must be a plain error, got %v", bad, err)
		}
	}
}

func TestHistoryPathLineFilter(t *testing.T) {
	if historyPathLineFilter(filepath.Join("a", `we"ird.txt`)) != nil {
		t.Fatal("names that JSON escapes are not pre-filtered")
	}
	keep := historyPathLineFilter(filepath.Join("dir", "Main.go"))
	if keep == nil || !keep([]byte(`{"path":"C:\\dir\\Main.go"}`)) || keep([]byte(`{"path":"other.go"}`)) {
		t.Fatal("pre-filter must pass lines naming the file and drop others")
	}
	if runtime.GOOS == "windows" && !keep([]byte(`{"path":"c:/DIR/MAIN.GO"}`)) {
		t.Fatal("pre-filter folds ASCII case on windows")
	}
}
