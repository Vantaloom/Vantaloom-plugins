package filehistory

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"strings"
)

// gitignore 语法的规则（.gitignore、内置排除清单、用户在设置里加的排除 / 保留规则
// 共用一套解析与匹配）。语义按 gitignore(5)：
//   - 空行与 # 开头的行忽略；\# \! 转义；行尾空格去掉（\ 结尾保留）
//   - ! 开头 = 反选（重新包含）
//   - / 结尾 = 只匹配目录
//   - 中间或开头带 / = 相对规则文件所在目录锚定；否则匹配任意层级的名字
//   - * ? [..] 不跨 /；** 跨层级（开头 **/、结尾 /**、中间 /**/）
//
// 匹配时同一组规则里最后一条命中的说了算（与 git 相同）。

type ignoreRuleKind uint8

const (
	ignoreRuleLiteral ignoreRuleKind = iota // 名字完全相等（无通配符）
	ignoreRuleSuffix                        // "*.ext" 这类：名字以后缀结尾
	ignoreRuleRegexp
)

type ignoreRule struct {
	pattern  string // 原文（诊断用）
	negate   bool
	dirOnly  bool
	anchored bool // true = 匹配相对路径；false = 只匹配最后一段名字
	kind     ignoreRuleKind
	text     string // literal / suffix 的比较串（大小写不敏感时已转小写）
	re       *regexp.Regexp
	// literalPrefix 是锚定规则在第一个通配符之前的部分（保留规则据此判断「这个
	// 被排除的目录下面可能还有要保留的东西」）。
	literalPrefix string
	anchoredLine  string
	fold          bool
}

// ignoreCaseDefault：Windows / macOS 的文件系统默认大小写不敏感，git 在那里也默认
// core.ignorecase=true。
var ignoreCaseDefault = runtime.GOOS == "windows" || runtime.GOOS == "darwin"

// parseIgnoreLines 解析 .gitignore 文件里的行：空行、注释、编译不了的行一律跳过（与 git
// 对待仓库里 .gitignore 的方式相同——别人仓库里的一行怪规则不能让整次扫描失败）。
func parseIgnoreLines(lines []string, fold bool) []ignoreRule {
	rules := make([]ignoreRule, 0, len(lines))
	for _, line := range lines {
		if rule, ok, err := parseIgnoreRule(line, fold); ok && err == nil {
			rules = append(rules, rule)
		}
	}
	return rules
}

// compileConfigPatterns 严格编译规则数据文件里的模式：每一条都必须是一条有效规则，
// 否则返回点名那条模式的错误。label 用来在错误里指出它在哪个列表。
func compileConfigPatterns(label string, patterns []string, fold bool) ([]ignoreRule, error) {
	rules := make([]ignoreRule, 0, len(patterns))
	for index, pattern := range patterns {
		rule, err := compileConfigPattern(pattern, fold)
		if err != nil {
			return nil, fmt.Errorf("filehistory: %s[%d] pattern %q: %w", label, index, pattern, err)
		}
		rules = append(rules, rule)
	}
	return rules, nil
}

func compileConfigPattern(pattern string, fold bool) (ignoreRule, error) {
	if strings.TrimSpace(pattern) == "" {
		return ignoreRule{}, errors.New("empty pattern")
	}
	if strings.ContainsAny(pattern, "\r\n") {
		return ignoreRule{}, errors.New("pattern contains a line break")
	}
	if strings.HasPrefix(pattern, "#") {
		return ignoreRule{}, errors.New(`starts with "#", which gitignore treats as a comment; write "\#" to match a literal "#"`)
	}
	rule, ok, err := parseIgnoreRule(pattern, fold)
	if err != nil {
		return ignoreRule{}, err
	}
	if !ok {
		return ignoreRule{}, errors.New("pattern matches nothing")
	}
	return rule, nil
}

// parseIgnoreRule 解析一行。ok=false 且 err=nil 表示这一行不是规则（空行、注释、只剩
// 修饰符）；err 非空表示通配符编译不了。
func parseIgnoreRule(line string, fold bool) (ignoreRule, bool, error) {
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "#") {
		return ignoreRule{}, false, nil
	}
	// 行尾空格去掉，除非被反斜杠转义。
	for strings.HasSuffix(line, " ") && !strings.HasSuffix(line, "\\ ") {
		line = line[:len(line)-1]
	}
	if line == "" {
		return ignoreRule{}, false, nil
	}
	rule := ignoreRule{pattern: line, fold: fold}
	switch {
	case strings.HasPrefix(line, "!"):
		rule.negate = true
		line = line[1:]
	case strings.HasPrefix(line, "\\!"), strings.HasPrefix(line, "\\#"):
		line = line[1:]
	}
	if strings.HasSuffix(line, "/") {
		rule.dirOnly = true
		line = strings.TrimRight(line, "/")
	}
	if line == "" {
		return ignoreRule{}, false, nil
	}
	if strings.Contains(line, "/") {
		rule.anchored = true
		line = strings.TrimPrefix(line, "/")
	}
	if fold {
		line = strings.ToLower(line)
	}
	if !rule.anchored && !hasGlobMeta(line) {
		rule.kind = ignoreRuleLiteral
		rule.text = unescapeGlob(line)
		return rule, true, nil
	}
	if !rule.anchored && strings.HasPrefix(line, "*") && !hasGlobMeta(line[1:]) {
		rule.kind = ignoreRuleSuffix
		rule.text = unescapeGlob(line[1:])
		return rule, true, nil
	}
	re, err := regexp.Compile("^" + globToRegexp(line) + "$")
	if err != nil {
		return ignoreRule{}, false, fmt.Errorf("invalid glob: %w", err)
	}
	rule.kind = ignoreRuleRegexp
	rule.re = re
	if rule.anchored {
		rule.anchoredLine = line
		if index := strings.IndexAny(line, "*?["); index >= 0 {
			rule.literalPrefix = line[:index]
		} else {
			rule.literalPrefix = line
		}
	}
	return rule, true, nil
}

func hasGlobMeta(pattern string) bool {
	return strings.ContainsAny(pattern, "*?[\\")
}

func unescapeGlob(pattern string) string {
	if !strings.Contains(pattern, "\\") {
		return pattern
	}
	var builder strings.Builder
	for index := 0; index < len(pattern); index++ {
		if pattern[index] == '\\' && index+1 < len(pattern) {
			index++
		}
		builder.WriteByte(pattern[index])
	}
	return builder.String()
}

func globToRegexp(pattern string) string {
	var builder strings.Builder
	for index := 0; index < len(pattern); index++ {
		char := pattern[index]
		switch char {
		case '*':
			if index+1 < len(pattern) && pattern[index+1] == '*' {
				atStart := index == 0 || pattern[index-1] == '/'
				next := index + 2
				atEnd := next == len(pattern)
				if atStart && atEnd {
					builder.WriteString(".*")
					index = next - 1
					continue
				}
				if atStart && next < len(pattern) && pattern[next] == '/' {
					builder.WriteString("(?:.*/)?")
					index = next
					continue
				}
			}
			builder.WriteString("[^/]*")
		case '?':
			builder.WriteString("[^/]")
		case '[':
			end := strings.IndexByte(pattern[index+1:], ']')
			if end < 0 {
				builder.WriteString(regexp.QuoteMeta("["))
				continue
			}
			class := pattern[index+1 : index+1+end]
			if strings.HasPrefix(class, "!") {
				class = "^" + class[1:]
			}
			class = strings.ReplaceAll(class, "\\", "\\\\")
			builder.WriteString("[" + class + "]")
			index += end + 1
		case '\\':
			if index+1 < len(pattern) {
				index++
				builder.WriteString(regexp.QuoteMeta(pattern[index : index+1]))
			}
		default:
			// 按字节切片拼回去：多字节 UTF-8（中文路径）原样保留，string(byte) 会把它拆成乱码。
			builder.WriteString(regexp.QuoteMeta(pattern[index : index+1]))
		}
	}
	return builder.String()
}

// match 判断规则是否命中。rel 是相对规则基准目录的 / 分隔路径，name 是最后一段。
func (rule *ignoreRule) match(rel string, name string, isDir bool) bool {
	if rule.dirOnly && !isDir {
		return false
	}
	if rule.fold {
		rel = strings.ToLower(rel)
		name = strings.ToLower(name)
	}
	switch rule.kind {
	case ignoreRuleLiteral:
		return name == rule.text
	case ignoreRuleSuffix:
		return strings.HasSuffix(name, rule.text)
	}
	if rule.anchored {
		return rule.re.MatchString(rel)
	}
	return rule.re.MatchString(name)
}

// ignoreVerdict：一组规则对一条路径的结论。
type ignoreVerdict uint8

const (
	ignoreNoMatch ignoreVerdict = iota
	ignoreExcluded
	ignoreIncluded // 反选规则命中（!pattern）
)

func matchRules(rules []ignoreRule, rel string, name string, isDir bool) ignoreVerdict {
	for index := len(rules) - 1; index >= 0; index-- {
		if rules[index].match(rel, name, isDir) {
			if rules[index].negate {
				return ignoreIncluded
			}
			return ignoreExcluded
		}
	}
	return ignoreNoMatch
}

// readIgnoreFile 读一份 .gitignore / info/exclude。文件不存在是常态（返回 nil, nil）；
// 其余读错误如实返回。
func readIgnoreFile(path string, fold bool) ([]ignoreRule, error) {
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer file.Close()
	var lines []string
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return parseIgnoreLines(lines, fold), nil
}
