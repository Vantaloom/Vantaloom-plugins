package filehistory

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// 改动账本：只追加的 mutations.jsonl，一行一条 MutationRecord（JSON 形状与旧版一致）。
// 内容快照存在全局对象仓里，账本只记引用串。

// mutationSchema 是 MutationRecord.Schema 的当前值。
const mutationSchema = 1

// MutationRecord 是一次改动（一次工具调用、一条命令、一轮 run-diff）的账目。
type MutationRecord struct {
	Schema    int              `json:"schema"`
	ID        string           `json:"id"`
	RunID     string           `json:"runId"`
	CallID    string           `json:"callId"`
	ToolName  string           `json:"toolName"`
	Operation string           `json:"operation"`
	Status    string           `json:"status"`
	Arguments map[string]any   `json:"arguments,omitempty"`
	Changes   []MutationChange `json:"changes"`
	CreatedAt time.Time        `json:"createdAt"`
	// PluginID 是代哪个插件做的这次改动（空 = 宿主自己的工具）。
	PluginID string `json:"pluginId,omitempty"`
	// RunStartedAt 是这条记录所描述工作的实际开始时间（与追加时间不同时才有）：run-diff
	// 记录跨整轮，后台命令结束得比开始晚得多。回退按 MutationEffectiveTime 分类，开始于
	// 截断点之前的工作即使记录追加在截断点之后也保留。
	RunStartedAt *time.Time `json:"runStartedAt,omitempty"`
}

// MutationChange 是一条记录里一个文件（或目录）的前后状态。
type MutationChange struct {
	MachineID string       `json:"machineId"`
	Path      string       `json:"path"`
	Kind      string       `json:"kind"` // created / modified / deleted
	Before    FileSnapshot `json:"before"`
	After     FileSnapshot `json:"after"`
	Diff      string       `json:"diff,omitempty"`
	Additions int          `json:"additions,omitempty"`
	Deletions int          `json:"deletions,omitempty"`
}

// FileSnapshot 是一个文件在某一刻的状态。
type FileSnapshot struct {
	Exists bool `json:"exists"`
	// IsDir 标记目录状态（run-diff 记录目录的建 / 删，回退才能补删 / 重建目录骨架）。
	// 目录状态不带内容（SHA256 / ObjectRef 为空）。
	IsDir      bool      `json:"isDir,omitempty"`
	SHA256     string    `json:"sha256,omitempty"`
	ObjectRef  string    `json:"objectRef,omitempty"`
	Size       int64     `json:"size,omitempty"`
	Mode       uint32    `json:"mode,omitempty"`
	ModifiedAt time.Time `json:"modifiedAt,omitempty"`
	// Unsaved 标记「不保存内容」时记下的状态：只有指纹（SHA256 / Size），内容刻意没存
	// （ObjectRef 为空）。
	Unsaved bool `json:"unsaved,omitempty"`
}

// MutationEffectiveTime 是回退判断一条记录是否属于被丢弃尾部时用的时间：记了开始时间
// （run-diff、后台命令）用开始时间，否则用追加时间。
func MutationEffectiveTime(record MutationRecord) time.Time {
	if record.RunStartedAt != nil && !record.RunStartedAt.IsZero() {
		return *record.RunStartedAt
	}
	return record.CreatedAt
}

// Ledger 是一份 mutations.jsonl 账本。并发安全（进程内追加串行化）；同一份账本只应有
// 一个写入进程。
type Ledger struct {
	path        string
	store       *ObjectStore
	mu          sync.Mutex
	tailChecked bool
	preview     *spanCache
}

// OpenLedger 打开账本文件 path（不存在没关系，第一次 Append 时创建），内容快照存进 store。
func OpenLedger(path string, store *ObjectStore) (*Ledger, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("filehistory: ledger path is empty")
	}
	if store == nil {
		return nil, errors.New("filehistory: ledger needs an object store")
	}
	return &Ledger{path: filepath.Clean(path), store: store}, nil
}

// Path 是账本文件路径。
func (ledger *Ledger) Path() string {
	return ledger.path
}

// Store 是账本的对象仓。
func (ledger *Ledger) Store() *ObjectStore {
	return ledger.store
}

// NewMutationID 生成记录 id：`mut-YYYYMMDDhhmmss-<10 位十六进制>`（UTC）。
func NewMutationID() string {
	var buffer [5]byte
	_, _ = rand.Read(buffer[:]) // crypto/rand.Read 不会返回错误（失败时直接让进程崩溃）
	return "mut-" + time.Now().UTC().Format("20060102150405") + "-" + hex.EncodeToString(buffer[:])
}

// Append 追加一条记录：Schema 置为当前值，ID 为空时生成，CreatedAt 为零时取现在（UTC）；
// 这些回填对调用方可见。
func (ledger *Ledger) Append(record *MutationRecord) error {
	if record == nil {
		return errors.New("filehistory: append a nil mutation record")
	}
	record.Schema = mutationSchema
	if record.ID == "" {
		record.ID = NewMutationID()
	}
	if record.CreatedAt.IsZero() {
		record.CreatedAt = time.Now().UTC()
	}
	line, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("filehistory: encode mutation record: %w", err)
	}
	line = append(line, '\n')

	ledger.mu.Lock()
	defer ledger.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(ledger.path), 0o755); err != nil {
		return fmt.Errorf("filehistory: create ledger dir: %w", err)
	}
	if !ledger.tailChecked {
		if err := dropTornTail(ledger.path); err != nil {
			return fmt.Errorf("filehistory: repair ledger tail: %w", err)
		}
		ledger.tailChecked = true
	}
	file, err := os.OpenFile(ledger.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("filehistory: open ledger: %w", err)
	}
	if _, err := file.Write(line); err != nil {
		_ = file.Close()
		return fmt.Errorf("filehistory: append to ledger: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("filehistory: close ledger: %w", err)
	}
	return nil
}

// dropTornTail 截掉账本末尾没有换行结尾的半条记录（进程死在追加中途留下的）。读侧本来就
// 把它当作不存在；不截掉的话下一条追加会粘在它后面，变成一行坏在中间的记录。
func dropTornTail(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	size := info.Size()
	if size == 0 {
		return nil
	}
	last := make([]byte, 1)
	if _, err := file.ReadAt(last, size-1); err != nil {
		return err
	}
	if last[0] == '\n' {
		return nil
	}
	// 往前找最后一个换行，截到它后面。
	chunk := make([]byte, 64*1024)
	end := size
	for end > 0 {
		start := end - int64(len(chunk))
		if start < 0 {
			start = 0
		}
		part := chunk[:end-start]
		if _, err := file.ReadAt(part, start); err != nil {
			return err
		}
		if index := bytes.LastIndexByte(part, '\n'); index >= 0 {
			return file.Truncate(start + int64(index) + 1)
		}
		end = start
	}
	return file.Truncate(0)
}

// Records 读出全部记录（按追加顺序）。账本不存在 = 没有记录。
func (ledger *Ledger) Records() ([]MutationRecord, error) {
	return ledger.recordsWhere(nil)
}

// recordsWhere 只解码 keep 放行的原始行（keep 为 nil = 全部）。keep 只能用作粗筛：它放行
// 的行仍按记录字段精确判断，它拦下的行必须确定不相关。
//
// 中间任何一行解码不了都返回错误；唯一容忍的是文件末尾那条没有换行结尾的行——进程死在
// 追加中途留下的半条记录，当作不存在。
func (ledger *Ledger) recordsWhere(keep func(line []byte) bool) ([]MutationRecord, error) {
	file, err := os.Open(ledger.path)
	if errors.Is(err, fs.ErrNotExist) {
		return []MutationRecord{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("filehistory: open ledger: %w", err)
	}
	defer file.Close()

	records := []MutationRecord{}
	reader := bufio.NewReaderSize(file, 64*1024)
	for lineNo := 1; ; lineNo++ {
		raw, readErr := reader.ReadBytes('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return nil, fmt.Errorf("filehistory: read ledger: %w", readErr)
		}
		complete := readErr == nil
		line := bytes.TrimSpace(raw)
		if len(line) > 0 && (keep == nil || keep(line)) {
			var record MutationRecord
			if err := json.Unmarshal(line, &record); err != nil {
				if !complete {
					break // 末尾没写完的半条记录
				}
				return nil, fmt.Errorf("filehistory: ledger %s line %d: %w", ledger.path, lineNo, err)
			}
			records = append(records, record)
		}
		if !complete {
			break
		}
	}
	return records, nil
}

// SnapshotContent 是改文件时记录前后状态的入口。saveContent=true 把内容存进对象仓；
// false 只记指纹（SHA256 / Size）并标 Unsaved。Mode / ModifiedAt 由调用方补。
func (ledger *Ledger) SnapshotContent(data []byte, saveContent bool) (FileSnapshot, error) {
	if !saveContent {
		return FileSnapshot{Exists: true, SHA256: sha256Hex(data), Size: int64(len(data)), Unsaved: true}, nil
	}
	sha, err := ledger.store.Put(data)
	if err != nil {
		return FileSnapshot{}, err
	}
	return FileSnapshot{Exists: true, SHA256: sha, ObjectRef: ObjectRefForSHA(sha), Size: int64(len(data))}, nil
}

// CollectObjectSHAs 把账本里引用到的对象 sha256 加进 into（给 GC 构建引用集合用）。
// 账本读不了就返回错误——调用方据此一个对象都不删。
func (ledger *Ledger) CollectObjectSHAs(into map[string]bool) error {
	return ledger.StreamChanges(context.Background(), 0, func(record *RollbackRecord) error {
		for _, change := range record.Changes {
			for _, snapshot := range []FileSnapshot{change.Before, change.After} {
				if snapshot.ObjectRef == "" {
					continue
				}
				sha, ok := ParseObjectRef(snapshot.ObjectRef)
				if !ok {
					return fmt.Errorf("filehistory: ledger %s record %s: invalid object ref %q", ledger.path, record.ID, snapshot.ObjectRef)
				}
				into[sha] = true
			}
		}
		return nil
	}, nil)
}
