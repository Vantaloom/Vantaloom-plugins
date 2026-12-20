package filehistory

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

// 按文件看历史：列出一个文件在账本里出现过的每一版，读出某一版的内容。

// maxVersionContentBytes 是读一版内容时最多返回的字节数，超出截断并标 Truncated。
const maxVersionContentBytes = 4 * 1024 * 1024

// Version 是一个文件的一版：某条记录里这个文件改之前（before）或改之后（after）的状态。
type Version struct {
	ID         string    `json:"id"` // <mutationId>:<state>
	MutationID string    `json:"mutationId"`
	State      string    `json:"state"` // before / after
	Kind       string    `json:"kind"`
	MachineID  string    `json:"machineId"`
	Path       string    `json:"path"`
	CreatedAt  time.Time `json:"createdAt"`
	Additions  int       `json:"additions,omitempty"`
	Deletions  int       `json:"deletions,omitempty"`
	Size       int64     `json:"size,omitempty"`
	SHA256     string    `json:"sha256,omitempty"`
}

// VersionContent 是一版的内容。文本（!IsBinary）按 utf-8 原样给，二进制给 base64；
// 超过 4 MiB 截断并标 Truncated（Size 仍是这一版的完整大小）。
type VersionContent struct {
	MutationID string    `json:"mutationId"`
	State      string    `json:"state"`
	MachineID  string    `json:"machineId"`
	Path       string    `json:"path"`
	Name       string    `json:"name"`
	MimeType   string    `json:"mimeType,omitempty"`
	Size       int64     `json:"size"`
	Modified   time.Time `json:"modified"` // 记录的时间
	Encoding   string    `json:"encoding"` // utf-8 / base64
	Content    string    `json:"content"`
	Truncated  bool      `json:"truncated,omitempty"`
}

// FileVersions 列出 (machineID, path) 这个文件的全部版本，新的在前；同一条记录里先
// after 后 before，不存在的一侧不列。machineID 为空 = 本机。
func (ledger *Ledger) FileVersions(machineID string, path string) ([]Version, error) {
	pathValue := filepath.Clean(filepath.FromSlash(strings.TrimSpace(path)))
	if strings.TrimSpace(path) == "" || pathValue == "." {
		return nil, errors.New("filehistory: file versions: path is required")
	}
	machineID = NormalizeMachineID(machineID)
	// 文件浏览器每选一个文件就来一次：超大会话的账本有几十万条，只解码提到这个文件名的行。
	records, err := ledger.recordsWhere(historyPathLineFilter(pathValue))
	if err != nil {
		return nil, err
	}
	versions := []Version{}
	for index := len(records) - 1; index >= 0; index-- {
		record := records[index]
		for _, change := range record.Changes {
			if NormalizeMachineID(change.MachineID) != machineID || !sameHistoryPath(change.Path, pathValue) {
				continue
			}
			if change.After.Exists {
				versions = append(versions, versionFromChange(record, change, "after", change.After))
			}
			if change.Before.Exists {
				versions = append(versions, versionFromChange(record, change, "before", change.Before))
			}
		}
	}
	return versions, nil
}

// VersionContent 读出记录 mutationID 里 (machineID, path) 这个文件 state（before / after）
// 那一版的内容。记录、文件或这一侧不存在，内容没存或已被回收，都返回满足
// errors.Is(err, fs.ErrNotExist) 的错误。
func (ledger *Ledger) VersionContent(mutationID string, state string, machineID string, path string) (*VersionContent, error) {
	mutationID = strings.TrimSpace(mutationID)
	if mutationID == "" {
		return nil, errors.New("filehistory: version content: mutation id is required")
	}
	state = strings.ToLower(strings.TrimSpace(state))
	if state != "before" && state != "after" {
		return nil, fmt.Errorf("filehistory: version content: state must be \"before\" or \"after\", got %q", state)
	}
	pathValue := filepath.Clean(filepath.FromSlash(strings.TrimSpace(path)))
	if strings.TrimSpace(path) == "" || pathValue == "." {
		return nil, errors.New("filehistory: version content: path is required")
	}
	machineID = NormalizeMachineID(machineID)

	var keep func([]byte) bool
	if literalInJSON(mutationID) {
		needle := []byte(mutationID)
		keep = func(line []byte) bool { return bytesContains(line, needle) }
	}
	records, err := ledger.recordsWhere(keep)
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		if record.ID != mutationID {
			continue
		}
		for _, change := range record.Changes {
			if NormalizeMachineID(change.MachineID) != machineID || !sameHistoryPath(change.Path, pathValue) {
				continue
			}
			snapshot := change.After
			if state == "before" {
				snapshot = change.Before
			}
			data, err := ledger.store.ReadSnapshot(snapshot)
			if err != nil {
				return nil, err
			}
			truncated := false
			if len(data) > maxVersionContentBytes {
				data = data[:maxVersionContentBytes]
				truncated = true
			}
			content := &VersionContent{
				MutationID: record.ID,
				State:      state,
				MachineID:  NormalizeMachineID(change.MachineID),
				Path:       change.Path,
				Name:       filepath.Base(change.Path),
				MimeType:   mime.TypeByExtension(strings.ToLower(filepath.Ext(change.Path))),
				Size:       snapshot.Size,
				Modified:   record.CreatedAt,
				Truncated:  truncated,
			}
			if IsBinary(data) {
				content.Encoding = "base64"
				content.Content = base64.StdEncoding.EncodeToString(data)
			} else {
				content.Encoding = "utf-8"
				content.Content = string(data)
				if content.MimeType == "" {
					content.MimeType = "text/plain; charset=utf-8"
				}
			}
			return content, nil
		}
		return nil, fmt.Errorf("filehistory: mutation %s has no change for %s: %w", mutationID, path, fs.ErrNotExist)
	}
	return nil, fmt.Errorf("filehistory: mutation %s not found: %w", mutationID, fs.ErrNotExist)
}

func versionFromChange(record MutationRecord, change MutationChange, state string, snapshot FileSnapshot) Version {
	return Version{
		ID:         record.ID + ":" + state,
		MutationID: record.ID,
		State:      state,
		Kind:       change.Kind,
		MachineID:  NormalizeMachineID(change.MachineID),
		Path:       change.Path,
		CreatedAt:  record.CreatedAt,
		Additions:  change.Additions,
		Deletions:  change.Deletions,
		Size:       snapshot.Size,
		SHA256:     snapshot.SHA256,
	}
}

// historyPathLineFilter 给账本做字节粗筛：记录里的路径（无论正反斜杠、是否 Clean 过）
// 一定字面含有文件名本身。Windows 上 sameHistoryPath 不分大小写，粗筛也按 ASCII 大小写
// 无关比；文件名里有 JSON 会转义的字符或非 ASCII（大小写折叠不保证一致）就不筛。
func historyPathLineFilter(pathValue string) func(line []byte) bool {
	base := filepath.Base(pathValue)
	if base == "" || base == "." || base == string(filepath.Separator) || !literalInJSON(base) {
		return nil
	}
	if runtime.GOOS != "windows" {
		needle := []byte(base)
		return func(line []byte) bool { return bytesContains(line, needle) }
	}
	for i := 0; i < len(base); i++ {
		if base[i] >= utf8.RuneSelf {
			return nil
		}
	}
	return func(line []byte) bool { return containsFoldASCII(line, base) }
}

func bytesContains(haystack []byte, needle []byte) bool {
	return bytes.Contains(haystack, needle)
}

func containsFoldASCII(haystack []byte, needle string) bool {
	pattern := []byte(needle)
	n := len(pattern)
	for i := 0; i+n <= len(haystack); i++ {
		if bytes.EqualFold(haystack[i:i+n], pattern) {
			return true
		}
	}
	return false
}

// literalInJSON：value 写进 JSON 时逐字节不变（encoding/json 默认会转义 HTML 字符、
// 控制字符、引号、反斜杠与 U+2028/2029）。
func literalInJSON(value string) bool {
	if value == "" || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		switch {
		case r < 0x20, r == '"', r == '\\', r == '<', r == '>', r == '&', r == ' ', r == ' ':
			return false
		}
	}
	return true
}

func sameHistoryPath(left string, right string) bool {
	left = filepath.Clean(filepath.FromSlash(left))
	right = filepath.Clean(filepath.FromSlash(right))
	if runtime.GOOS == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}
