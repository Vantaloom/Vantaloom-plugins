package filehistory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// 工作区起止扫描（回退覆盖面引擎）。
//
// 按工具记的账只看得见经工具做的写入；构建脚本、git checkout/reset、python gen.py、交互
// 终端对工作区做的事都看不见，回退也就还原不了。这里 jj 式地补上：每轮（主线 run）开始与
// 结束各对每个本地工作区根目录做一次增量快照，把起止差异记成一条合成的 MutationRecord
// （Operation "run-diff"），其 Before 是 run 开始时的内容。
//
// 增量沿用 jj 工作副本的办法：每个根目录一份持久索引，记每个文件的 (size, mtimeNs, sha,
// objectRef)。size+mtime 与索引相同、且 mtime 早于索引自己的保存时间减 2 秒（同一时钟
// 刻度里的写入绝不信任；FAT/exFAT 的 mtime 粒度是 2 秒）、且索引里有 sha 的文件不重读。
// 变了的、新出现的文件哈希后把内容存进对象仓——run 开始时那一版因此日后可还原。

const (
	// scanMaxEntries 是一次扫描最多收录的条目数（文件 + 目录）。超过就标 Capped：改动
	// 检测（因而回退覆盖）不完整，回退预览必须说明。
	scanMaxEntries = 20000
	// scanMaxTotalBytes 是一次扫描最多写进对象仓的内容总量（大根目录的第一次扫描付全价，
	// 之后只存变了的文件）。超过的条目降级成只有 sha（能发现、不能还原），并标 Capped。
	scanMaxTotalBytes = 768 * 1024 * 1024
	// scanMtimeSlack 是索引保存时刻附近的不信任窗口。
	scanMtimeSlack = 2 * time.Second
	// runDiffDetailLimit：改动文件数不超过它时才给每个文件渲染 unified diff 正文（界面卡片）；
	// 再多就只带快照。
	runDiffDetailLimit = 50

	indexSchema = 1

	// WorkspaceToolName / RunDiffOperation 标识 mutations.jsonl 里合成的 run-diff 记录。
	WorkspaceToolName = "workspace"
	RunDiffOperation  = "run-diff"
)

// TreeEntry 是扫描树 / 持久索引里一个文件（或目录）的状态。目录条目不带内容——它们让
// run-diff 能报告目录的建 / 删，回退才能补删 / 重建目录骨架。SHA 为空 = 内容没捕获
// （超过单文件上限或读不了），只能按 size+mtime 发现改动；ObjectRef 为空而 SHA 非空 =
// 超过了扫描总量上限，能证明改动、不能还原。
type TreeEntry struct {
	Path      string `json:"path"` // 绝对路径
	IsDir     bool   `json:"isDir,omitempty"`
	SHA       string `json:"sha,omitempty"`
	Size      int64  `json:"size"`
	Mode      uint32 `json:"mode,omitempty"`
	MtimeNs   int64  `json:"mtimeNs"`
	ObjectRef string `json:"objectRef,omitempty"`
}

// Tree 是扫描一个根目录的结果：键是相对根目录的路径（系统分隔符；Windows 上转小写）。
type Tree struct {
	Excluded int
	Root     string
	Files    map[string]TreeEntry
	// Capped：扫描不完整——条目数或内容总量封顶，或有条目读不了。
	Capped bool
	// HasDirs：这棵树记录了目录条目。DiffTrees 只在两侧都有目录条目时报告目录改动，
	// 一棵不记目录的树不会让每个目录都看起来是新建的。
	HasDirs   bool
	ScannedAt time.Time
}

type indexFile struct {
	Schema    int                  `json:"schema"`
	Root      string               `json:"root"`
	SavedAtNs int64                `json:"savedAtNs"`
	Files     map[string]TreeEntry `json:"files"`
}

// Scanner 增量扫描工作区根目录，内容存进对象仓。同一个 Scanner（即同一个 Filter）应当
// 用于一轮的起止两次扫描：.gitignore 读一次后冻结，两次扫描对同一路径的判定一致。
type Scanner struct {
	rollback         bool
	tracked, parents map[string]bool
	store            *ObjectStore
	filter           *Filter
	maxEntries       int
	maxTotalBytes    int64
}

// NewScanner 建一个扫描器。
func NewScanner(store *ObjectStore, filter *Filter) (*Scanner, error) {
	if store == nil {
		return nil, errors.New("filehistory: scanner needs an object store")
	}
	if filter == nil {
		return nil, errors.New("filehistory: scanner needs a filter")
	}
	return &Scanner{store: store, filter: filter, maxEntries: scanMaxEntries, maxTotalBytes: scanMaxTotalBytes}, nil
}

// Filter 是扫描器用的过滤器。
func (scanner *Scanner) Filter() *Filter {
	return scanner.filter
}

// IndexFileName 是根目录 root 的持久索引的建议文件名（按规范化路径哈希）。
func IndexFileName(root string) string {
	sum := sha256.Sum256([]byte(comparePath(filepath.Clean(root))))
	return hex.EncodeToString(sum[:8]) + ".json"
}

// ScanRoot 扫描一个本地根目录（绝对路径），用 indexPath 处的持久索引跳过没变的文件，
// 新的 / 变了的内容存进对象仓，扫完把索引写回 indexPath。根目录不存在得到一棵空树（被删掉
// 的文件夹不能让这一轮失败）。索引文件损坏、对象仓写不进、过滤器读 .gitignore 出错都返回错误。
func (scanner *Scanner) ScanRoot(ctx context.Context, root string, indexPath string) (*Tree, error) {
	if !filepath.IsAbs(root) {
		return nil, fmt.Errorf("filehistory: scan root must be an absolute path, got %q", root)
	}
	if strings.TrimSpace(indexPath) == "" {
		return nil, errors.New("filehistory: scan index path is empty")
	}
	root = filepath.Clean(root)
	tree := &Tree{Root: root, Files: map[string]TreeEntry{}, HasDirs: true, ScannedAt: time.Now().UTC()}
	info, err := os.Stat(root)
	if err != nil {
		if isMissing(err) {
			return tree, nil
		}
		return nil, fmt.Errorf("filehistory: stat scan root: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("filehistory: scan root %s is not a directory", root)
	}

	index, err := loadIndex(indexPath, root)
	if err != nil {
		return nil, err
	}
	var trustBefore int64
	if index != nil {
		trustBefore = index.SavedAtNs - scanMtimeSlack.Nanoseconds()
	}

	count := 0
	var storedBytes int64
	maxFileBytes := scanner.filter.MaxFileBytes()
	walkErr := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if path == root {
				return walkErr
			}
			if !isMissing(walkErr) {
				tree.Capped = true // 读不了的条目：这次扫描不完整
			}
			return nil
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if scanner.skipRollback(root, path, rel, true) {
				return filepath.SkipDir
			}
			// 目录本身也记一条（只记存在，不带内容），与文件共用条目上限。
			count++
			if count > scanner.maxEntries {
				tree.Capped = true
				return filepath.SkipAll
			}
			info, err := entry.Info()
			if err != nil {
				if !isMissing(err) {
					tree.Capped = true
				}
				return filepath.SkipDir
			}
			tree.Files[comparePath(rel)] = TreeEntry{Path: path, IsDir: true, Mode: uint32(info.Mode().Perm())}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		if scanner.skipRollback(root, path, rel, false) {
			return nil
		}
		count++
		if count > scanner.maxEntries {
			tree.Capped = true
			return filepath.SkipAll
		}
		info, err := entry.Info()
		if err != nil {
			if !isMissing(err) {
				tree.Capped = true
			}
			return nil
		}
		key := comparePath(rel)
		mtimeNs := info.ModTime().UnixNano()
		size := info.Size()
		mode := uint32(info.Mode().Perm())

		// jj 式 stat 缓存：size+mtime 与索引相同、mtime 早于索引保存时刻（减宽限）、索引里
		// 有 sha（或它本来就超上限）⇒ 信任索引，不重读。
		if index != nil {
			if prev, ok := index.Files[key]; ok &&
				prev.Size == size && prev.MtimeNs == mtimeNs && mtimeNs < trustBefore &&
				(prev.SHA != "" || size > maxFileBytes) {
				prev.Path = path
				prev.Mode = mode
				tree.Files[key] = prev
				return nil
			}
		}

		statOnly := TreeEntry{Path: path, Size: size, Mode: mode, MtimeNs: mtimeNs}
		if size > maxFileBytes {
			// 太大不存内容：只能按 size/mtime 发现改动，不能还原。
			tree.Files[key] = statOnly
			return nil
		}
		data, truncated, err := readFileLimited(ctx, path, maxFileBytes)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			tree.Files[key] = statOnly // 读不了：记下它存在，内容没捕获
			return nil
		}
		if truncated {
			tree.Files[key] = statOnly // stat 之后又写大了
			return nil
		}
		if scanner.rollback && Classify(path, false, scanner.tracked[comparePath(path)], false, data).Excluded {
			tree.Excluded++
			return nil
		}
		sha := sha256Hex(data)
		objectRef := ""
		if storedBytes+int64(len(data)) <= scanner.maxTotalBytes {
			if _, err := scanner.store.Put(data); err != nil {
				return err
			}
			objectRef = ObjectRefForSHA(sha)
			storedBytes += int64(len(data))
		} else {
			tree.Capped = true
		}
		tree.Files[key] = TreeEntry{Path: path, SHA: sha, Size: size, Mode: mode, MtimeNs: mtimeNs, ObjectRef: objectRef}
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("filehistory: scan %s: %w", root, walkErr)
	}
	if err := scanner.filter.Err(); err != nil {
		return nil, err
	}
	if err := saveIndex(indexPath, root, tree); err != nil {
		return nil, err
	}
	return tree, nil
}

func loadIndex(indexPath string, root string) (*indexFile, error) {
	data, err := os.ReadFile(indexPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("filehistory: read scan index: %w", err)
	}
	var index indexFile
	if err := json.Unmarshal(data, &index); err != nil {
		return nil, fmt.Errorf("filehistory: scan index %s is corrupt (delete it to rescan from scratch): %w", indexPath, err)
	}
	if index.Schema != indexSchema {
		return nil, fmt.Errorf("filehistory: scan index %s has schema %d, want %d", indexPath, index.Schema, indexSchema)
	}
	if !samePath(index.Root, root) {
		return nil, fmt.Errorf("filehistory: scan index %s belongs to root %s, not %s", indexPath, index.Root, root)
	}
	return &index, nil
}

func saveIndex(indexPath string, root string, tree *Tree) error {
	data, err := json.Marshal(indexFile{
		Schema:    indexSchema,
		Root:      root,
		SavedAtNs: time.Now().UnixNano(),
		Files:     tree.Files,
	})
	if err != nil {
		return fmt.Errorf("filehistory: encode scan index: %w", err)
	}
	if err := writeFileAtomic(indexPath, data); err != nil {
		return fmt.Errorf("filehistory: write scan index: %w", err)
	}
	return nil
}

// ReadIndexObjectSHAs 把扫描索引引用到的对象 sha256 加进 into（给 GC 构建引用集合用：
// 索引里被信任的条目日后还会被当作 run 开始时的内容引用）。索引不存在不算错。
func ReadIndexObjectSHAs(indexPath string, into map[string]bool) error {
	data, err := os.ReadFile(indexPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("filehistory: read scan index: %w", err)
	}
	var index indexFile
	if err := json.Unmarshal(data, &index); err != nil {
		return fmt.Errorf("filehistory: scan index %s is corrupt: %w", indexPath, err)
	}
	for _, entry := range index.Files {
		if entry.ObjectRef == "" {
			continue
		}
		sha, ok := ParseObjectRef(entry.ObjectRef)
		if !ok {
			return fmt.Errorf("filehistory: scan index %s: invalid object ref %q", indexPath, entry.ObjectRef)
		}
		into[sha] = true
	}
	return nil
}

// DiffTrees 比较同一根目录 run 开始与结束的两棵树，返回逐文件的改动（Before = 开始状态，
// After = 结束状态，机器 id 为本机）。只报告能证明的差异：缺内容哈希的一侧按 size+mtime
// 比。开始有、结束没收、文件却还在磁盘上（被排除规则剪掉或扫描封顶）的不算删除。文件
// ↔ 目录的类型翻转报告为 modified。改动不超过 50 个时给每个文件渲染 diff 正文。
func (scanner *Scanner) DiffTrees(before *Tree, after *Tree) ([]MutationChange, error) {
	if before == nil || after == nil {
		return nil, errors.New("filehistory: diff trees: nil tree")
	}
	keys := map[string]struct{}{}
	for key := range before.Files {
		keys[key] = struct{}{}
	}
	for key := range after.Files {
		keys[key] = struct{}{}
	}
	ordered := make([]string, 0, len(keys))
	for key := range keys {
		ordered = append(ordered, key)
	}
	sort.Strings(ordered)

	changes := make([]MutationChange, 0)
	dirsComparable := before.HasDirs && after.HasDirs
	for _, key := range ordered {
		left, leftOK := before.Files[key]
		right, rightOK := after.Files[key]
		if (left.IsDir || right.IsDir) && !dirsComparable {
			continue // 有一侧不记目录：只有目录的键会被误判成建 / 删
		}
		if leftOK && !rightOK && !left.IsDir && left.Path != "" {
			// 结束扫描没收它、文件却还在（被排除规则剪掉、或扫描封顶）：不是删除。
			_, err := os.Lstat(left.Path)
			if err == nil {
				continue
			}
			if !isMissing(err) {
				return nil, fmt.Errorf("filehistory: diff trees: stat %s: %w", left.Path, err)
			}
		}
		if leftOK && rightOK {
			if left.IsDir && right.IsDir {
				continue // 目录没有内容可变
			}
			if left.IsDir != right.IsDir {
				// 类型翻转（文件 ↔ 目录）：如实报告，回退时拒绝并提示手动处理，不去猜破坏性的顺序。
				path := left.Path
				if path == "" {
					path = right.Path
				}
				changes = append(changes, MutationChange{
					MachineID: LocalMachineID,
					Path:      path,
					Kind:      "modified",
					Before:    treeEntrySnapshot(left, true),
					After:     treeEntrySnapshot(right, true),
				})
				continue
			}
			if left.SHA != "" && right.SHA != "" {
				if left.SHA == right.SHA {
					continue
				}
			} else if left.Size == right.Size && left.MtimeNs == right.MtimeNs {
				continue // 至少一侧没有内容哈希、stat 相同：证明不了有差异
			}
		}
		path := left.Path
		if path == "" {
			path = right.Path
		}
		changes = append(changes, MutationChange{
			MachineID: LocalMachineID,
			Path:      path,
			Kind:      changeKind(leftOK, rightOK),
			Before:    treeEntrySnapshot(left, leftOK),
			After:     treeEntrySnapshot(right, rightOK),
		})
	}

	// 改动少时才渲染 diff 正文（界面卡片）；大面积变动（构建产物、git checkout）只带快照。
	if len(changes) > 0 && len(changes) <= runDiffDetailLimit {
		for i := range changes {
			change := &changes[i]
			if change.Before.IsDir || change.After.IsDir {
				continue
			}
			beforeData, beforeOK, err := scanner.diffContent(change.Before)
			if err != nil {
				return nil, err
			}
			afterData, afterOK, err := scanner.diffContent(change.After)
			if err != nil {
				return nil, err
			}
			if !beforeOK || !afterOK {
				continue // 有一侧内容没捕获：没法渲染
			}
			name := change.Path
			if rel, err := filepath.Rel(before.Root, change.Path); err == nil && !strings.HasPrefix(rel, "..") {
				name = filepath.ToSlash(rel)
			}
			change.Diff, change.Additions, change.Deletions = UnifiedDiff(name, beforeData, afterData)
		}
	}
	return changes, nil
}

// diffContent 读一侧的内容用于渲染 diff：不存在的一侧是空内容；内容没捕获（无引用）的
// 一侧不能渲染（ok=false）；引用了却读不出来是错误。
func (scanner *Scanner) diffContent(snapshot FileSnapshot) ([]byte, bool, error) {
	if !snapshot.Exists {
		return nil, true, nil
	}
	if snapshot.ObjectRef == "" {
		return nil, false, nil
	}
	data, err := scanner.store.ReadSnapshot(snapshot)
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

func treeEntrySnapshot(entry TreeEntry, exists bool) FileSnapshot {
	if !exists {
		return FileSnapshot{Exists: false}
	}
	if entry.IsDir {
		return FileSnapshot{Exists: true, IsDir: true, Mode: entry.Mode}
	}
	return FileSnapshot{
		Exists:     true,
		SHA256:     entry.SHA,
		ObjectRef:  entry.ObjectRef,
		Size:       entry.Size,
		Mode:       entry.Mode,
		ModifiedAt: time.Unix(0, entry.MtimeNs).UTC(),
	}
}

// FilterRunDiffChanges 去掉已被这一轮自己的逐工具记录完全解释的改动：某路径最早记录的
// Before 与最后记录的 After 和树 diff 完全一致，就不再重复报告（界面上会出现两次）。工具
// 解释不了的（shell / 终端写的、工具之前就被改过的）保留。
func FilterRunDiffChanges(changes []MutationChange, runMutations []MutationRecord) []MutationChange {
	if len(changes) == 0 || len(runMutations) == 0 {
		return changes
	}
	type span struct {
		first FileSnapshot
		last  FileSnapshot
	}
	spans := map[string]*span{}
	for _, mutation := range runMutations {
		for _, change := range mutation.Changes {
			key := MutationPathKey(change.MachineID, change.Path)
			entry, ok := spans[key]
			if !ok {
				entry = &span{first: change.Before}
				spans[key] = entry
			}
			entry.last = change.After
		}
	}
	kept := make([]MutationChange, 0, len(changes))
	for _, change := range changes {
		if entry, ok := spans[MutationPathKey(change.MachineID, change.Path)]; ok {
			if snapshotStateEqual(entry.first, change.Before) && snapshotStateEqual(entry.last, change.After) {
				continue
			}
		}
		kept = append(kept, change)
	}
	return kept
}

// snapshotStateEqual 按存在性 + 内容哈希比较两份状态。
func snapshotStateEqual(a FileSnapshot, b FileSnapshot) bool {
	if a.Exists != b.Exists {
		return false
	}
	if !a.Exists {
		return true
	}
	return a.SHA256 != "" && strings.EqualFold(a.SHA256, b.SHA256)
}

// BuildRunDiffRecord 把一轮剩下的工作区改动包成合成的 run-diff 记录。RunStartedAt 记 run
// 开始时间：回退按有效时间排序，run-diff 的 Before（run 开始时的内容）压过同一文件之后
// 任何逐工具的 Before；截断点落在 run 中途时整轮 diff 保持不动。capped 时 Arguments 带
// {"capped": true}。
func BuildRunDiffRecord(runID string, startedAt time.Time, capped bool, changes []MutationChange) MutationRecord {
	started := startedAt.UTC()
	record := MutationRecord{
		Schema:       mutationSchema,
		ID:           NewMutationID(),
		RunID:        runID,
		ToolName:     WorkspaceToolName,
		Operation:    RunDiffOperation,
		Status:       "done",
		Changes:      changes,
		CreatedAt:    time.Now().UTC(),
		RunStartedAt: &started,
	}
	if capped {
		record.Arguments = map[string]any{"capped": true}
	}
	return record
}
