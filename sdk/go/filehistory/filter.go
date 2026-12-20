package filehistory

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

// 快照的排除规则（工作区起止扫描 + 命令改动快照共用）。
//
// 每轮起止扫描会把工作区里每个文件的内容存进对象仓，回退才能逐字节还原。构建产物、
// 依赖目录、编译缓存（Gradle 的 .gradle/、Rust 的 target/、Python 的 __pycache__ …）
// 正常情况下不进 git，存它们只是浪费磁盘与扫描时间。这里按优先级判定一条路径：
//
//  1. 版本库内部目录（.git .hg .svn …）与 .vantaloom 永远跳过（Rules.AlwaysSkippedDirs）
//  2. 用户的「保留」规则命中 → 收（压过下面所有排除）
//  3. 实时 .gitignore：多层级、多仓库（见 gitignoreChainLocked）。显式反选（!pattern）
//     命中 → 收，连内置清单也压过（仓库明说要跟踪它）
//  4. 内置排除清单（Rules.BuiltinExcludes）
//  5. 用户追加的排除规则
//  6. .gitignore 排除
//
// 一个目录被排除就整棵剪掉（git 的「父目录被排除，子路径无法再被重新包含」，即上级
// 覆盖下级）。两个例外让剪枝不丢真正要跟踪的东西：被 .gitignore 排除的目录本身或其
// 直接子目录是另一个 git 仓库的根（嵌套仓库，例如工作区仓库忽略了 repos/，里面克隆着
// agent 要改的仓库）；保留规则指向这个目录下面的路径。这两种情况目录照常进入，但只收
// 嵌套仓库 / 保留规则指到的那些，其余仍按被排除处理。

// Filter 是一次快照（或一轮的起止两次扫描）用的过滤器。同一实例在起止两次扫描之间
// 复用：读过的 .gitignore 被缓存（冻结），本轮里改了 .gitignore 不会让结束扫描对同一批
// 文件给出不同的判定（那会被误报成整批新建 / 删除）。并发安全。
type Filter struct {
	rules *compiledRules

	mu         sync.Mutex
	ignoreFile map[string][]ignoreRule // 目录 → 它自己的 .gitignore（仓库根还含 info/exclude）
	repoRoot   map[string]bool
	chains     map[string][]ignoreScope
	enclosing  map[string]string
	partial    map[string]partialDir
	err        error // 第一个读 .gitignore / git 元数据的错误（见 Err）
}

type ignoreScope struct {
	base  string
	rules []ignoreRule
}

// partialDir：被排除、但因嵌套仓库 / 保留规则仍要进入的目录（两者可同时成立）。
type partialDir uint8

const (
	partialNone       partialDir = 0
	partialNestedRepo partialDir = 1 << 0
	partialKeep       partialDir = 1 << 1
)

// NewFilter 把规则编译成过滤器；规则校验不过时返回点名坏模式的错误。
func NewFilter(rules *Rules) (*Filter, error) {
	compiled, err := compileRules(rules)
	if err != nil {
		return nil, err
	}
	return &Filter{
		rules:      compiled,
		ignoreFile: map[string][]ignoreRule{},
		repoRoot:   map[string]bool{},
		chains:     map[string][]ignoreScope{},
		enclosing:  map[string]string{},
		partial:    map[string]partialDir{},
	}, nil
}

// MaxFileBytes 是单文件内容上限（settings.maxFileMB）。
func (filter *Filter) MaxFileBytes() int64 {
	return filter.rules.maxFileBytes
}

// Err 返回判定过程中遇到的第一个 I/O 错误（.gitignore / info/exclude / .git 指针文件读不了，
// 嵌套仓库探测时目录读不了）。非空时这个过滤器给出的判定可能不完整，扫描据此失败。
func (filter *Filter) Err() error {
	filter.mu.Lock()
	defer filter.mu.Unlock()
	return filter.err
}

func (filter *Filter) noteErrLocked(err error) {
	if err != nil && filter.err == nil {
		filter.err = err
	}
}

// Skip 判断 root 下的 rel（相对 root，/ 或系统分隔符均可）是否不进快照；目录返回
// true = 整棵剪掉。root 本身（rel 为空或 "."）不跳过；跑出 root 的路径（绝对路径、..）
// 不属于这个根的快照，返回 true。
func (filter *Filter) Skip(root string, rel string, isDir bool) bool {
	root = filepath.Clean(root)
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." {
		return false
	}
	if filepath.IsAbs(clean) || filepath.VolumeName(clean) != "" || clean == ".." ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return true
	}
	return filter.skipPath(root, filepath.Join(root, clean), filepath.ToSlash(clean), isDir)
}

// skipPath 是 Skip 的本体：path 是绝对路径，rel 是它相对 root 的 / 分隔形态。
func (filter *Filter) skipPath(root string, path string, rel string, isDir bool) bool {
	name := filepath.Base(path)
	if isDir && filter.rules.alwaysSkipped[strings.ToLower(name)] {
		return true
	}
	if !isDir && name == ".git" {
		return true // worktree / 子模块的 .git 指针文件
	}
	parent := filepath.Dir(path)

	filter.mu.Lock()
	defer filter.mu.Unlock()

	if mode := filter.partial[parent]; mode != partialNone {
		if matchRules(filter.rules.keep, rel, name, isDir) == ignoreExcluded {
			return false
		}
		if isDir && mode&partialNestedRepo != 0 && filter.isRepoRootLocked(path) {
			return false
		}
		if isDir && filter.keepUnderLocked(rel) {
			filter.partial[path] = partialKeep
			return false
		}
		return true
	}

	if matchRules(filter.rules.keep, rel, name, isDir) == ignoreExcluded {
		return false
	}
	gitVerdict := ignoreNoMatch
	if filter.rules.useGitignore {
		gitVerdict = filter.gitignoreVerdictLocked(root, path, name, isDir)
		if gitVerdict == ignoreIncluded {
			return false
		}
	}
	excluded := false
	byGitignoreOnly := false
	switch {
	case filter.rules.useBuiltin && matchRules(filter.rules.builtin, rel, name, isDir) == ignoreExcluded:
		excluded = true
	case matchRules(filter.rules.extra, rel, name, isDir) == ignoreExcluded:
		excluded = true
	case gitVerdict == ignoreExcluded:
		excluded = true
		byGitignoreOnly = true
	}
	if !excluded {
		return false
	}
	if !isDir {
		return true
	}
	if byGitignoreOnly && filter.isRepoRootLocked(path) {
		// 被上级仓库忽略的目录本身就是一个仓库：它归自己的 .gitignore 管。
		return false
	}
	mode := partialNone
	if filter.keepUnderLocked(rel) {
		mode |= partialKeep
	}
	if byGitignoreOnly && filter.hasNestedRepoChildLocked(path) {
		mode |= partialNestedRepo
	}
	if mode != partialNone {
		filter.partial[path] = mode
		return false
	}
	return true
}

// keepUnderLocked：有保留规则指向 rel 这个目录下面的路径。
func (filter *Filter) keepUnderLocked(rel string) bool {
	prefix := rel + "/"
	for index := range filter.rules.keep {
		rule := &filter.rules.keep[index]
		if rule.negate || !rule.anchored {
			continue
		}
		literal := rule.literalPrefix
		if rule.kind != ignoreRuleRegexp {
			literal = rule.text
		}
		if rule.fold {
			prefix = strings.ToLower(prefix)
		}
		if strings.HasPrefix(literal, prefix) {
			return true
		}
		// 通配符在 rel 之上（build/**/*.json、build/*/x.json）：rel 落在固定前缀之下，
		// 且规则还有更深的段（或有 **）时，下面仍可能有要保留的东西。
		if rule.kind == ignoreRuleRegexp && rule.anchoredLine != literal && strings.HasPrefix(prefix, literal) {
			if strings.Contains(rule.anchoredLine, "**") ||
				strings.Count(rule.anchoredLine, "/") > strings.Count(rel, "/") {
				return true
			}
		}
	}
	return false
}

// nestedRepoProbeLimit：探测「被忽略目录的直接子目录里有没有仓库」时最多看这么多项。
const nestedRepoProbeLimit = 256

func (filter *Filter) hasNestedRepoChildLocked(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !isMissing(err) {
			filter.noteErrLocked(fmt.Errorf("filehistory: probe nested repositories in %s: %w", dir, err))
		}
		return false
	}
	for index, entry := range entries {
		if index >= nestedRepoProbeLimit {
			break
		}
		if entry.IsDir() && filter.isRepoRootLocked(filepath.Join(dir, entry.Name())) {
			return true
		}
	}
	return false
}

func (filter *Filter) isRepoRootLocked(dir string) bool {
	if known, ok := filter.repoRoot[dir]; ok {
		return known
	}
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	if err != nil && !isMissing(err) {
		filter.noteErrLocked(fmt.Errorf("filehistory: probe %s: %w", filepath.Join(dir, ".git"), err))
	}
	result := err == nil
	filter.repoRoot[dir] = result
	return result
}

// gitignoreVerdictLocked 用 path 所在目录的规则链判定。
func (filter *Filter) gitignoreVerdictLocked(root string, path string, name string, isDir bool) ignoreVerdict {
	chain := filter.gitignoreChainLocked(filepath.Dir(path), filter.enclosingStopLocked(root))
	for index := len(chain) - 1; index >= 0; index-- {
		scope := chain[index]
		rel, err := filepath.Rel(scope.base, path)
		if err != nil {
			continue
		}
		if verdict := matchRules(scope.rules, filepath.ToSlash(rel), name, isDir); verdict != ignoreNoMatch {
			return verdict
		}
	}
	return ignoreNoMatch
}

// enclosingStopLocked：root 在某个仓库里面时，规则链一直接到那个仓库的根（仓库根到
// root 之间各层的 .gitignore 同样生效）；不在任何仓库里时从 root 起算。
func (filter *Filter) enclosingStopLocked(root string) string {
	if stop, ok := filter.enclosing[root]; ok {
		return stop
	}
	stop := root
	for dir := root; ; {
		if filter.isRepoRootLocked(dir) {
			stop = dir
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	filter.enclosing[root] = stop
	return stop
}

// gitignoreChainLocked 返回 dir 生效的 .gitignore 规则链（从外到内）。多仓库：链在
// 仓库根处断开——嵌套仓库只认自己的规则，外层仓库的规则不越过它（git 本身也是这样
// 对待嵌套仓库的）；同一仓库里越深的 .gitignore 越靠后、优先级越高。
func (filter *Filter) gitignoreChainLocked(dir string, stop string) []ignoreScope {
	key := dir + "\x00" + stop
	if chain, ok := filter.chains[key]; ok {
		return chain
	}
	var base []ignoreScope
	parent := filepath.Dir(dir)
	if !filter.isRepoRootLocked(dir) && dir != stop && parent != dir {
		base = filter.gitignoreChainLocked(parent, stop)
	}
	chain := base
	if rules := filter.ignoreRulesLocked(dir); len(rules) > 0 {
		chain = append(append([]ignoreScope(nil), base...), ignoreScope{base: dir, rules: rules})
	}
	filter.chains[key] = chain
	return chain
}

func (filter *Filter) ignoreRulesLocked(dir string) []ignoreRule {
	if rules, ok := filter.ignoreFile[dir]; ok {
		return rules
	}
	var rules []ignoreRule
	if filter.isRepoRootLocked(dir) {
		gitDir, err := commonGitDir(dir)
		filter.noteErrLocked(err)
		if gitDir != "" {
			exclude, err := readIgnoreFile(filepath.Join(gitDir, "info", "exclude"), ignoreCaseDefault)
			filter.noteErrLocked(err)
			rules = append(rules, exclude...)
		}
	}
	own, err := readIgnoreFile(filepath.Join(dir, ".gitignore"), ignoreCaseDefault)
	filter.noteErrLocked(err)
	rules = append(rules, own...)
	filter.ignoreFile[dir] = rules
	return rules
}

// commonGitDir 返回仓库 dir 的公共 git 目录（info/exclude 所在处）。.git 是文件时
// （worktree / 子模块）按 "gitdir: <路径>" 找到真正的 git 目录；worktree 的 git 目录
// 里还有 commondir 指回主仓库的 .git。.git 不存在返回 ""。
func commonGitDir(dir string) (string, error) {
	gitPath := filepath.Join(dir, ".git")
	info, err := os.Stat(gitPath)
	if err != nil {
		if isMissing(err) {
			return "", nil
		}
		return "", fmt.Errorf("filehistory: stat %s: %w", gitPath, err)
	}
	gitDir := gitPath
	if !info.IsDir() {
		data, err := os.ReadFile(gitPath)
		if err != nil {
			return "", fmt.Errorf("filehistory: read %s: %w", gitPath, err)
		}
		line := strings.TrimSpace(string(data))
		if !strings.HasPrefix(line, "gitdir:") {
			return "", fmt.Errorf("filehistory: %s is a file without a \"gitdir:\" line", gitPath)
		}
		gitDir = strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
		if !filepath.IsAbs(gitDir) {
			gitDir = filepath.Join(dir, gitDir)
		}
	}
	data, err := os.ReadFile(filepath.Join(gitDir, "commondir"))
	if err == nil {
		common := strings.TrimSpace(string(data))
		if !filepath.IsAbs(common) {
			common = filepath.Join(gitDir, common)
		}
		return filepath.Clean(common), nil
	}
	if !isMissing(err) {
		return "", fmt.Errorf("filehistory: read %s: %w", filepath.Join(gitDir, "commondir"), err)
	}
	return filepath.Clean(gitDir), nil
}

// isMissing：路径不存在（含中间一段不是目录）。
func isMissing(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
