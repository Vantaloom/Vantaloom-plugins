package filehistory

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// 命令改动快照：shell 命令里「明确在改某个文件」的那一类（edit-class），执行前后各对
// 工作区根目录做一次快照，差异记成改动。构建 / 测试 / 运行类命令会碰大量生成文件、临时
// 文件，一律不跟踪，免得淹没改动账本。

// DefaultCommandSnapshotMaxFiles 是一次命令快照最多收录的文件数。
const DefaultCommandSnapshotMaxFiles = 2000

// editClassBuildToolPattern 匹配构建 / 测试 / 打包 / 运行时工具（整词）。命令里出现任何
// 一个就绝不是 edit-class——哪怕带重定向（`npm run build > log.txt`）：构建输出重定向到
// 日志文件不能触发工作区 diff。
var editClassBuildToolPattern = regexp.MustCompile(`(?i)\b(npm|pnpm|yarn|npx|node|deno|bun|go|cargo|rustc|make|cmake|gradle|gradlew|mvn|maven|ant|python|python3|pip|pip3|poetry|tsc|webpack|vite|rollup|esbuild|next|nuxt|jest|vitest|mocha|pytest|tox|docker|docker-compose|podman|git|bash|sh|zsh|fish|dotnet|msbuild|ninja|bazel|rake|composer|phpunit)\b`)

// editClassInPlacePattern 匹配意图明确是改某个文件的原地编辑器与写入器（整词习语，
// `sedately` 不会撞上 `sed`）。
var editClassInPlacePattern = regexp.MustCompile(`(?i)(\bsed\s+(-[a-z]*i|--in-place)|\bperl\s+(-[a-z]*i|.*\b-i\b)|\b(g?awk)\b.*-i\s+inplace|\bpatch\b|\bdd\b[^|]*\bof=|\btruncate\b|\bed\b|\btee\b|\bset-content\b|\badd-content\b|\bout-file\b|\bset-item\b|\bnew-item\b[^|]*-itemtype\s+file|\[io\.file\]::writeall(text|bytes|lines)|\bexport-csv\b|\bconvertto-json\b)`)

// editClassRedirectPattern 匹配无害的内容输出命令重定向到一个具体文件路径（heredoc
// `cat <<EOF > file` 也由开头的 cat + 重定向覆盖）。
var editClassRedirectPattern = regexp.MustCompile(`(?i)\b(echo|printf|cat|type|get-content)\b.*>>?\s*("[^"]+"|'[^']+'|[^\s|&>]+)`)

// editClassNullSinkPattern 匹配常见的空设备，重定向到它们不算改文件。
var editClassNullSinkPattern = regexp.MustCompile(`(?i)>>?\s*('?"?)(/dev/null|nul|\$null)('?"?)\s*$`)

// CommandIsEditClass 判断一条 shell 命令的明确意图是不是编辑 / 写入某个具体文件（跨 shell、
// 跨平台）。刻意保守：构建 / 测试 / 打包 / 运行类工具（最先检查）一律不算；有歧义的复制 /
// 移动也不算。宁可漏报，不要噪音。
func CommandIsEditClass(command string) bool {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return false
	}
	lower := strings.ToLower(trimmed)

	// 关键排除：命令里任何位置出现构建 / 测试 / 打包 / 运行工具，哪怕重定向到文件也不算。
	if editClassBuildToolPattern.MatchString(lower) {
		return false
	}
	// 原地编辑器、PowerShell 文件 cmdlet、.NET 文件写入。
	if editClassInPlacePattern.MatchString(lower) {
		return true
	}
	// 内容输出重定向到一个具体（非空设备）文件。
	if editClassRedirectPattern.MatchString(lower) && !editClassNullSinkPattern.MatchString(lower) {
		return true
	}
	// 保守的复制 / 移动：只认单一来源、单一具体目标文件。
	return commandIsEditClassCopyMove(lower)
}

// commandIsEditClassCopyMove 处理 unix cp/mv 与 Windows copy/move：只在明确指向单个具体
// 目标文件时成立；xcopy / robocopy、递归、通配符、多来源一律不算。
func commandIsEditClassCopyMove(lower string) bool {
	fields := strings.Fields(lower)
	if len(fields) < 3 {
		return false
	}
	tool := fields[0]
	switch tool {
	case "cp", "mv", "copy", "move", "xcopy", "robocopy":
	default:
		return false
	}
	for _, f := range fields[1:] {
		if strings.HasPrefix(f, "-r") || f == "-recurse" || strings.Contains(f, "*") || strings.Contains(f, "?") {
			return false
		}
		if tool == "xcopy" && (f == "/s" || f == "/e") {
			return false
		}
		if tool == "robocopy" && (f == "/s" || f == "/e" || f == "/mir") {
			return false
		}
	}
	// xcopy / robocopy 是往目录里复制，太宽，排除。
	if tool == "xcopy" || tool == "robocopy" {
		return false
	}
	// cp/mv/copy/move：恰好一个来源 + 一个目标，目标要像个具体文件（有扩展名、不以分隔符结尾）。
	args := make([]string, 0, len(fields)-1)
	for _, f := range fields[1:] {
		if strings.HasPrefix(f, "-") || strings.HasPrefix(f, "/") {
			continue
		}
		args = append(args, f)
	}
	if len(args) != 2 {
		return false
	}
	dest := strings.Trim(args[1], `"'`)
	if dest == "" || strings.HasSuffix(dest, "/") || strings.HasSuffix(dest, "\\") {
		return false
	}
	return filepath.Ext(dest) != ""
}

// FileState 是命令快照里一个文件的状态（内容在内存里）。
type FileState struct {
	Path    string // 绝对路径
	Data    []byte
	SHA     string
	Mode    fs.FileMode
	ModTime time.Time
}

// RootSnapshot 是命令执行前 / 后对一个根目录的快照。Files 的键是相对根目录的路径
// （系统分隔符；Windows 上转小写）。超过单文件上限的文件不收（这类命令快照只看得见
// 上限以内的文件）。
type RootSnapshot struct {
	Root  string
	Files map[string]FileState
	// Capped：快照不完整——文件数封顶，或有条目读不了。此时只在一侧出现的文件不一定是
	// 真的新建 / 删除。
	Capped bool
}

// SnapshotRoot 对 root 做一次命令快照：按 filter 跳过排除项，单文件超过
// filter.MaxFileBytes() 的不收，最多 maxFiles 个文件（DefaultCommandSnapshotMaxFiles）。
// 同一条命令的前后两次快照必须用同一个 filter。
func SnapshotRoot(ctx context.Context, root string, filter *Filter, maxFiles int) (*RootSnapshot, error) {
	if filter == nil {
		return nil, errors.New("filehistory: snapshot root: filter is nil")
	}
	if maxFiles <= 0 {
		return nil, fmt.Errorf("filehistory: snapshot root: maxFiles must be positive, got %d", maxFiles)
	}
	if !filepath.IsAbs(root) {
		return nil, fmt.Errorf("filehistory: snapshot root must be an absolute path, got %q", root)
	}
	root = filepath.Clean(root)
	snapshot := &RootSnapshot{Root: root, Files: map[string]FileState{}}
	count := 0
	maxFileBytes := filter.MaxFileBytes()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if path == root {
				return walkErr
			}
			if !isMissing(walkErr) {
				snapshot.Capped = true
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
			if filter.skipPath(root, path, filepath.ToSlash(rel), true) {
				return filepath.SkipDir
			}
			return nil
		}
		if filter.skipPath(root, path, filepath.ToSlash(rel), false) {
			return nil
		}
		count++
		if count > maxFiles {
			snapshot.Capped = true
			return filepath.SkipAll
		}
		info, err := entry.Info()
		if err != nil {
			if !isMissing(err) {
				snapshot.Capped = true
			}
			return nil
		}
		if info.Size() > maxFileBytes {
			return nil
		}
		data, truncated, err := readFileLimited(ctx, path, maxFileBytes)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if !isMissing(err) {
				snapshot.Capped = true
			}
			return nil
		}
		if truncated {
			return nil
		}
		snapshot.Files[comparePath(rel)] = FileState{
			Path:    path,
			Data:    data,
			SHA:     sha256Hex(data),
			Mode:    info.Mode().Perm(),
			ModTime: info.ModTime(),
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("filehistory: snapshot %s: %w", root, err)
	}
	if err := filter.Err(); err != nil {
		return nil, err
	}
	return snapshot, nil
}

// SnapshotDiffOptions 是 DiffSnapshots 的参数。
type SnapshotDiffOptions struct {
	// MachineID 写进每条改动（空 = 本机）。
	MachineID string
	// SaveContent：前后内容存进对象仓（false = 只记指纹，标 Unsaved）。
	SaveContent bool
	// DisplayName 给出 diff 头里的文件名；nil 时用相对根目录的 / 路径。
	DisplayName func(path string) string
}

// DiffSnapshots 比较同一根目录在命令前后的两次快照，返回改动（按相对路径排序），前后状态
// 经 ledger.SnapshotContent 记录，带 unified diff 正文。
func DiffSnapshots(ledger *Ledger, before *RootSnapshot, after *RootSnapshot, options SnapshotDiffOptions) ([]MutationChange, error) {
	if ledger == nil {
		return nil, errors.New("filehistory: diff snapshots: ledger is nil")
	}
	if before == nil || after == nil {
		return nil, errors.New("filehistory: diff snapshots: nil snapshot")
	}
	if !samePath(before.Root, after.Root) {
		return nil, fmt.Errorf("filehistory: diff snapshots: roots differ (%s vs %s)", before.Root, after.Root)
	}
	displayName := options.DisplayName
	if displayName == nil {
		displayName = func(path string) string {
			if rel, err := filepath.Rel(before.Root, path); err == nil {
				return filepath.ToSlash(rel)
			}
			return filepath.ToSlash(path)
		}
	}
	machineID := NormalizeMachineID(options.MachineID)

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
	for _, key := range ordered {
		left, leftOK := before.Files[key]
		right, rightOK := after.Files[key]
		if leftOK && rightOK && left.SHA == right.SHA {
			continue
		}
		path := left.Path
		if path == "" {
			path = right.Path
		}
		leftSnapshot, err := commandFileSnapshot(ledger, left, leftOK, options.SaveContent)
		if err != nil {
			return nil, err
		}
		rightSnapshot, err := commandFileSnapshot(ledger, right, rightOK, options.SaveContent)
		if err != nil {
			return nil, err
		}
		diff, additions, deletions := UnifiedDiff(displayName(path), left.Data, right.Data)
		changes = append(changes, MutationChange{
			MachineID: machineID,
			Path:      path,
			Kind:      changeKind(leftOK, rightOK),
			Before:    leftSnapshot,
			After:     rightSnapshot,
			Diff:      diff,
			Additions: additions,
			Deletions: deletions,
		})
	}
	return changes, nil
}

func commandFileSnapshot(ledger *Ledger, state FileState, exists bool, saveContent bool) (FileSnapshot, error) {
	if !exists {
		return FileSnapshot{Exists: false}, nil
	}
	snapshot, err := ledger.SnapshotContent(state.Data, saveContent)
	if err != nil {
		return FileSnapshot{}, err
	}
	snapshot.Mode = uint32(state.Mode.Perm())
	snapshot.ModifiedAt = state.ModTime.UTC()
	return snapshot, nil
}
