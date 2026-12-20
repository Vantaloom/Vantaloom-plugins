package filehistory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

var mutationIDPattern = regexp.MustCompile(`^mut-\d{14}-[0-9a-f]{10}$`)

func newLedger(t *testing.T) (*Ledger, *ObjectStore) {
	t.Helper()
	store := newStore(t)
	ledger, err := OpenLedger(filepath.Join(t.TempDir(), "conv", "mutations.jsonl"), store)
	if err != nil {
		t.Fatal(err)
	}
	return ledger, store
}

func TestLedgerAppendFillsAndRoundTrips(t *testing.T) {
	ledger, _ := newLedger(t)
	if records, err := ledger.Records(); err != nil || len(records) != 0 {
		t.Fatalf("a missing ledger has no records: %v %v", records, err)
	}
	record := &MutationRecord{RunID: "run-1", CallID: "call-1", ToolName: "edit", Operation: "edit", Status: "done",
		Changes: []MutationChange{{MachineID: "local", Path: "/w/a.txt", Kind: "modified"}}}
	if err := ledger.Append(record); err != nil {
		t.Fatal(err)
	}
	if record.Schema != 1 || !mutationIDPattern.MatchString(record.ID) || record.CreatedAt.IsZero() {
		t.Fatalf("append must fill schema / id / createdAt: %+v", record)
	}
	fixed := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	if err := ledger.Append(&MutationRecord{ID: "mut-custom", CreatedAt: fixed}); err != nil {
		t.Fatal(err)
	}
	records, err := ledger.Records()
	if err != nil || len(records) != 2 {
		t.Fatalf("records: %v %v", records, err)
	}
	if records[0].ID != record.ID || records[0].Changes[0].Path != "/w/a.txt" || records[1].ID != "mut-custom" || !records[1].CreatedAt.Equal(fixed) {
		t.Fatalf("round trip: %+v", records)
	}
	if err := ledger.Append(nil); err == nil {
		t.Fatal("appending nil must fail")
	}
	if _, err := OpenLedger("", nil); err == nil {
		t.Fatal("OpenLedger without path/store must fail")
	}
}

// JSON 形状与旧版一致（字段名、omitempty）。
func TestMutationRecordJSONShape(t *testing.T) {
	started := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	record := MutationRecord{
		Schema: 1, ID: "mut-x", RunID: "r", CallID: "c", ToolName: "t", Operation: "o", Status: "done",
		Arguments: map[string]any{"capped": true}, PluginID: "p", RunStartedAt: &started,
		Changes: []MutationChange{{
			MachineID: "local", Path: "/a", Kind: "modified", Diff: "d", Additions: 1, Deletions: 2,
			Before: FileSnapshot{Exists: true, IsDir: false, SHA256: "s", ObjectRef: "objects/sha256/aa/s", Size: 3, Mode: 0o644, ModifiedAt: started},
			After:  FileSnapshot{Exists: true, Unsaved: true},
		}},
	}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	var generic map[string]any
	_ = json.Unmarshal(data, &generic)
	keys := func(m map[string]any) string {
		var out []string
		for key := range m {
			out = append(out, key)
		}
		sort.Strings(out)
		return strings.Join(out, ",")
	}
	if got := keys(generic); got != "arguments,callId,changes,createdAt,id,operation,pluginId,runId,runStartedAt,schema,status,toolName" {
		t.Fatalf("record keys: %s", got)
	}
	change := generic["changes"].([]any)[0].(map[string]any)
	if got := keys(change); got != "additions,after,before,deletions,diff,kind,machineId,path" {
		t.Fatalf("change keys: %s", got)
	}
	if got := keys(change["before"].(map[string]any)); got != "exists,mode,modifiedAt,objectRef,sha256,size" {
		t.Fatalf("snapshot keys: %s", got)
	}
	if got := keys(change["after"].(map[string]any)); got != "exists,modifiedAt,unsaved" {
		t.Fatalf("unsaved snapshot keys: %s", got)
	}
}

// 进程死在追加中途留下的半条记录：读侧当作不存在；下一次追加先把它截掉，不粘在一起。
func TestLedgerTornTail(t *testing.T) {
	ledger, _ := newLedger(t)
	if err := ledger.Append(&MutationRecord{ID: "mut-1"}); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(ledger.Path(), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.WriteString(`{"schema":1,"id":"mut-torn","chan`)
	_ = file.Close()
	records, err := ledger.Records()
	if err != nil || len(records) != 1 || records[0].ID != "mut-1" {
		t.Fatalf("a torn tail must read as absent: %+v %v", records, err)
	}
	// 新的 Ledger 实例（进程重启）追加时截掉半条。
	reopened, _ := OpenLedger(ledger.Path(), ledger.Store())
	if err := reopened.Append(&MutationRecord{ID: "mut-2"}); err != nil {
		t.Fatal(err)
	}
	records, err = reopened.Records()
	if err != nil || len(records) != 2 || records[1].ID != "mut-2" {
		t.Fatalf("append after a torn tail: %+v %v", records, err)
	}
	data, _ := os.ReadFile(ledger.Path())
	if strings.Contains(string(data), "mut-torn") {
		t.Fatal("the torn tail must be dropped")
	}
}

// 中间坏一行不是「没写完」：报错，不悄悄跳过。
func TestLedgerCorruptMiddleLineFails(t *testing.T) {
	ledger, _ := newLedger(t)
	_ = ledger.Append(&MutationRecord{ID: "mut-1"})
	file, _ := os.OpenFile(ledger.Path(), os.O_WRONLY|os.O_APPEND, 0)
	_, _ = file.WriteString("not json\n")
	_ = file.Close()
	_ = ledger.Append(&MutationRecord{ID: "mut-2"})
	if _, err := ledger.Records(); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("a corrupt middle line must fail with its line number: %v", err)
	}
}

func TestLedgerConcurrentAppends(t *testing.T) {
	ledger, _ := newLedger(t)
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := ledger.Append(&MutationRecord{Status: "done", Changes: []MutationChange{{Path: strings.Repeat("p", 2048)}}}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	records, err := ledger.Records()
	if err != nil || len(records) != 32 {
		t.Fatalf("concurrent appends: %d records, %v", len(records), err)
	}
}

func TestLedgerSnapshotContent(t *testing.T) {
	ledger, store := newLedger(t)
	saved, err := ledger.SnapshotContent([]byte("hello"), true)
	if err != nil {
		t.Fatal(err)
	}
	want := FileSnapshot{Exists: true, SHA256: shaOf([]byte("hello")), ObjectRef: ObjectRefForSHA(shaOf([]byte("hello"))), Size: 5}
	if !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved snapshot = %+v", saved)
	}
	if data, err := store.ReadSnapshot(saved); err != nil || string(data) != "hello" {
		t.Fatalf("read back: %q %v", data, err)
	}
	unsaved, err := ledger.SnapshotContent([]byte("secret"), false)
	if err != nil || !unsaved.Unsaved || unsaved.ObjectRef != "" || unsaved.SHA256 != shaOf([]byte("secret")) || unsaved.Size != 6 {
		t.Fatalf("unsaved snapshot = %+v %v", unsaved, err)
	}
	if ok, _ := store.Has(shaOf([]byte("secret"))); ok {
		t.Fatal("an unsaved snapshot must not store content")
	}
	refs := map[string]bool{}
	_ = ledger.Append(&MutationRecord{Changes: []MutationChange{{Before: unsaved, After: saved}}})
	if err := ledger.CollectObjectSHAs(refs); err != nil || len(refs) != 1 || !refs[saved.SHA256] {
		t.Fatalf("collected refs = %v %v", refs, err)
	}
}
