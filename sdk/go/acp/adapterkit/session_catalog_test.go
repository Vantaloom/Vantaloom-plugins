package adapterkit

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	acphostv1 "vantaloom.dev/proto/gen/vantaloom/plugins/acp_host/v1"
)

func writeSessionFiles(t *testing.T, n int) []SessionFile {
	t.Helper()
	dir := t.TempDir()
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	var out []SessionFile
	for i := range n {
		p := filepath.Join(dir, fmt.Sprintf("s%03d.jsonl", i))
		if err := os.WriteFile(p, []byte(fmt.Sprintf("title %d\n", i)), 0o600); err != nil {
			t.Fatal(err)
		}
		mod := base.Add(time.Duration(i) * time.Hour)
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
		sf, ok, err := StatSessionFile(p)
		if err != nil || !ok {
			t.Fatalf("stat %s: %v %v", p, ok, err)
		}
		out = append(out, sf)
	}
	return out
}

func TestSessionCatalogPeeksOnceAndPages(t *testing.T) {
	files := writeSessionFiles(t, 250)
	var peeks atomic.Int32
	peek := func(path string) (SessionPeek, error) {
		peeks.Add(1)
		raw, err := os.ReadFile(path)
		if err != nil {
			return SessionPeek{}, err
		}
		id := strings.TrimSuffix(filepath.Base(path), ".jsonl")
		cwd := "/w/a"
		if strings.HasSuffix(id, "7") {
			cwd = "/w/b"
		}
		return SessionPeek{ID: id, Title: strings.TrimSpace(string(raw)), Cwd: cwd, Hidden: strings.HasSuffix(id, "0")}, nil
	}
	cat := NewSessionCatalog()
	entries, err := cat.Peek(context.Background(), files, peek)
	if err != nil || len(entries) != 250 || peeks.Load() != 250 {
		t.Fatalf("first peek: %d entries, %d peeks, %v", len(entries), peeks.Load(), err)
	}
	if _, err := cat.Peek(context.Background(), files, peek); err != nil || peeks.Load() != 250 {
		t.Fatalf("second peek must come from the cache: %d peeks, %v", peeks.Load(), err)
	}

	page := PageSessions(entries, "x", []string{"/store"}, &acphostv1.AcpAdapterServiceListExternalSessionsRequest{Limit: 100})
	if page.GetTotal() != 225 || len(page.GetSessions()) != 100 || page.GetSessions()[0].GetSessionId() != "s249" {
		t.Fatalf("first page: total %d, %d rows, first %s", page.GetTotal(), len(page.GetSessions()), page.GetSessions()[0].GetSessionId())
	}
	if page.GetStoreDirs()[0] != "/store" || page.GetSessions()[0].GetSizeBytes() == 0 || page.GetSessions()[0].GetRuntimeId() != "x" {
		t.Fatalf("row fields: %+v", page.GetSessions()[0])
	}
	last := PageSessions(entries, "x", nil, &acphostv1.AcpAdapterServiceListExternalSessionsRequest{Limit: 100, Offset: 200})
	if len(last.GetSessions()) != 25 {
		t.Fatalf("last page has %d rows", len(last.GetSessions()))
	}
	beyond := PageSessions(entries, "x", nil, &acphostv1.AcpAdapterServiceListExternalSessionsRequest{Limit: 100, Offset: 900})
	if len(beyond.GetSessions()) != 0 || beyond.GetTotal() != 225 {
		t.Fatalf("offset past the end: %+v", beyond)
	}
	q := PageSessions(entries, "x", nil, &acphostv1.AcpAdapterServiceListExternalSessionsRequest{Query: "TITLE 12"})
	if q.GetTotal() != 10 { // title 12 and 121..129 (120 is hidden)
		t.Fatalf("query matched %d", q.GetTotal())
	}
	byCwd := PageSessions(entries, "x", nil, &acphostv1.AcpAdapterServiceListExternalSessionsRequest{WorkspaceCwd: "/w/b"})
	if byCwd.GetTotal() != 25 {
		t.Fatalf("folder filter matched %d", byCwd.GetTotal())
	}

	// A file that changed is read again.
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(files[3].Path, []byte("renamed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sf, _, _ := StatSessionFile(files[3].Path)
	files[3] = sf
	entries, _ = cat.Peek(context.Background(), files, peek)
	if peeks.Load() != 251 || entries[3].Title != "renamed" {
		t.Fatalf("changed file: %d peeks, title %q", peeks.Load(), entries[3].Title)
	}
}

func TestSessionCatalogErrors(t *testing.T) {
	files := writeSessionFiles(t, 3)
	gone := func(path string) (SessionPeek, error) {
		if strings.Contains(path, "s001") {
			return SessionPeek{}, fmt.Errorf("open: %w", fs.ErrNotExist)
		}
		return SessionPeek{ID: filepath.Base(path), Title: "t"}, nil
	}
	entries, err := NewSessionCatalog().Peek(context.Background(), files, gone)
	if err != nil || len(entries) != 2 {
		t.Fatalf("a vanished file is skipped: %d %v", len(entries), err)
	}
	broken := func(path string) (SessionPeek, error) {
		if strings.Contains(path, "s002") {
			return SessionPeek{}, errors.New("permission denied")
		}
		return SessionPeek{ID: filepath.Base(path), Title: "t"}, nil
	}
	if _, err := NewSessionCatalog().Peek(context.Background(), files, broken); err == nil || !strings.Contains(err.Error(), "s002") {
		t.Fatalf("an unreadable file fails the list with its path: %v", err)
	}
}

func TestOverrideEnvOrAndShortTitle(t *testing.T) {
	t.Setenv("VTL_TEST_STORE", "/from/env")
	ov := &acphostv1.RuntimeOverrideConfig{ExtraEnv: map[string]string{"VTL_TEST_STORE": "/from/agent"}}
	if got := OverrideEnvOr(ov, "VTL_TEST_STORE", "/def"); got != "/from/agent" {
		t.Fatalf("agent env first: %s", got)
	}
	if got := OverrideEnvOr(nil, "VTL_TEST_STORE", "/def"); got != "/from/env" {
		t.Fatalf("process env next: %s", got)
	}
	if got := OverrideEnvOr(nil, "VTL_TEST_UNSET_STORE", "/def"); got != "/def" {
		t.Fatalf("default last: %s", got)
	}
	if got := ShortTitle("  a\n b   c  ", 80); got != "a b c" {
		t.Fatalf("folded: %q", got)
	}
	if got := ShortTitle("你好世界你好", 4); got != "你好世界…" {
		t.Fatalf("cut by runes: %q", got)
	}
}
