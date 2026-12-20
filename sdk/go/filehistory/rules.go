package filehistory

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// 「哪些文件可以进快照 / diff」的定义是一份数据文件（default_rules.json 是内置默认，
// 用户那份由宿主决定放哪），不是代码里的表：设置页可以按组展示内置清单、开关内置清单与
// .gitignore、追加排除 / 保留规则、调单文件上限。

//go:embed default_rules.json
var defaultRulesJSON []byte

// MaxFileMBLimit 是 settings.maxFileMB 的上限：对象仓单个对象最大 64 MiB。
const MaxFileMBLimit = maxObjectBytes / (1024 * 1024)

// Rules 是快照规则数据文件的内容。
type Rules struct {
	// AlwaysSkippedDirs：任何配置下都跳过的目录名（版本库内部与 Vantaloom 自己的状态目录），
	// 大小写不敏感。
	AlwaysSkippedDirs []string `json:"alwaysSkippedDirs"`
	// BuiltinExcludes：内置排除清单，按技术栈分组（Group 是稳定的 id，界面按它取翻译）。
	// 只收「几乎从不被 git 跟踪」的中间产物、构建缓存与依赖目录。
	BuiltinExcludes []RuleGroup `json:"builtinExcludes"`
	// Settings：用户可调项。
	Settings RuleSettings `json:"settings"`
}

// RuleGroup 是内置排除清单的一组（gitignore 语法）。
type RuleGroup struct {
	Group    string   `json:"group"`
	Patterns []string `json:"patterns"`
}

// RuleSettings 是快照排除的可调项。
type RuleSettings struct {
	// UseBuiltin：启用内置排除清单。
	UseBuiltin bool `json:"useBuiltin"`
	// UseGitignore：实时探测 .gitignore（含 .git/info/exclude）并排除被忽略的路径。
	UseGitignore bool `json:"useGitignore"`
	// ExtraExcludes：追加排除，gitignore 语法，相对每个工作区根目录。
	ExtraExcludes []string `json:"extraExcludes"`
	// KeepPatterns：强制保留，gitignore 语法，相对每个工作区根目录；压过所有排除。
	KeepPatterns []string `json:"keepPatterns"`
	// MaxFileMB：单个文件超过它就只记大小与修改时间（能发现改动、不能还原内容）。1–64。
	MaxFileMB int `json:"maxFileMB"`
}

var embeddedDefaultRules = mustParseEmbeddedRules()

func mustParseEmbeddedRules() *Rules {
	rules, err := decodeRules(defaultRulesJSON)
	if err != nil {
		panic(fmt.Sprintf("filehistory: embedded default_rules.json: %v", err))
	}
	if _, err := compileRules(rules); err != nil {
		panic(fmt.Sprintf("filehistory: embedded default_rules.json: %v", err))
	}
	return rules
}

// DefaultRules 返回内置默认规则（每次一份独立的拷贝）。
func DefaultRules() *Rules {
	return embeddedDefaultRules.clone()
}

// LoadRules 读规则数据文件。文件不存在时先用内置默认播种（原样写入 default_rules.json
// 的字节）再返回默认规则；文件存在但读不了、不是合法 JSON、有未知字段或校验不过，都返回
// 错误（不退回默认）。
func LoadRules(path string) (*Rules, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("filehistory: rules path is empty")
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := writeFileAtomic(path, defaultRulesJSON); err != nil {
			return nil, fmt.Errorf("filehistory: seed rules file %s: %w", path, err)
		}
		return DefaultRules(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("filehistory: read rules file: %w", err)
	}
	rules, err := decodeRules(data)
	if err != nil {
		return nil, fmt.Errorf("filehistory: rules file %s: %w", path, err)
	}
	if err := rules.Validate(); err != nil {
		return nil, fmt.Errorf("filehistory: rules file %s: %w", path, err)
	}
	return rules, nil
}

// SaveRules 校验后原子写入规则数据文件。校验不过时不写，返回点名那条坏模式的错误。
func SaveRules(path string, rules *Rules) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("filehistory: rules path is empty")
	}
	if err := rules.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(rules.normalized(), "", "  ")
	if err != nil {
		return fmt.Errorf("filehistory: encode rules: %w", err)
	}
	if err := writeFileAtomic(path, append(data, '\n')); err != nil {
		return fmt.Errorf("filehistory: write rules file %s: %w", path, err)
	}
	return nil
}

// Validate 检查规则能否编译成过滤器：每条模式都必须是有效的 gitignore 规则，组名非空
// 且不重复，目录名不含路径分隔符，maxFileMB 在 1–64 之间。
func (rules *Rules) Validate() error {
	_, err := compileRules(rules)
	return err
}

func decodeRules(data []byte) (*Rules, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var rules Rules
	if err := decoder.Decode(&rules); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("decode: trailing data after the rules object")
	}
	return &rules, nil
}

// compiledRules 是 Rules 编译后的形态（Filter 用）。
type compiledRules struct {
	alwaysSkipped map[string]bool
	builtin       []ignoreRule
	useBuiltin    bool
	useGitignore  bool
	extra         []ignoreRule
	keep          []ignoreRule
	maxFileBytes  int64
}

func compileRules(rules *Rules) (*compiledRules, error) {
	if rules == nil {
		return nil, errors.New("filehistory: rules are nil")
	}
	compiled := &compiledRules{
		alwaysSkipped: make(map[string]bool, len(rules.AlwaysSkippedDirs)),
		useBuiltin:    rules.Settings.UseBuiltin,
		useGitignore:  rules.Settings.UseGitignore,
	}
	for index, name := range rules.AlwaysSkippedDirs {
		if strings.TrimSpace(name) == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
			return nil, fmt.Errorf("filehistory: alwaysSkippedDirs[%d] %q: must be a single directory name", index, name)
		}
		compiled.alwaysSkipped[strings.ToLower(name)] = true
	}
	seenGroups := make(map[string]bool, len(rules.BuiltinExcludes))
	for index, group := range rules.BuiltinExcludes {
		if strings.TrimSpace(group.Group) == "" {
			return nil, fmt.Errorf("filehistory: builtinExcludes[%d]: group name is empty", index)
		}
		if seenGroups[group.Group] {
			return nil, fmt.Errorf("filehistory: builtinExcludes[%d]: duplicate group %q", index, group.Group)
		}
		seenGroups[group.Group] = true
		// 内置清单恒按大小写不敏感匹配（与旧版一致）。
		groupRules, err := compileConfigPatterns(fmt.Sprintf("builtinExcludes[group %q]", group.Group), group.Patterns, true)
		if err != nil {
			return nil, err
		}
		compiled.builtin = append(compiled.builtin, groupRules...)
	}
	var err error
	if compiled.extra, err = compileConfigPatterns("settings.extraExcludes", rules.Settings.ExtraExcludes, ignoreCaseDefault); err != nil {
		return nil, err
	}
	if compiled.keep, err = compileConfigPatterns("settings.keepPatterns", rules.Settings.KeepPatterns, ignoreCaseDefault); err != nil {
		return nil, err
	}
	if rules.Settings.MaxFileMB < 1 || rules.Settings.MaxFileMB > MaxFileMBLimit {
		return nil, fmt.Errorf("filehistory: settings.maxFileMB %d: must be between 1 and %d", rules.Settings.MaxFileMB, MaxFileMBLimit)
	}
	compiled.maxFileBytes = int64(rules.Settings.MaxFileMB) * 1024 * 1024
	return compiled, nil
}

func (rules *Rules) clone() *Rules {
	out := &Rules{
		AlwaysSkippedDirs: append([]string(nil), rules.AlwaysSkippedDirs...),
		BuiltinExcludes:   make([]RuleGroup, len(rules.BuiltinExcludes)),
		Settings:          rules.Settings,
	}
	for index, group := range rules.BuiltinExcludes {
		out.BuiltinExcludes[index] = RuleGroup{Group: group.Group, Patterns: append([]string(nil), group.Patterns...)}
	}
	out.Settings.ExtraExcludes = append([]string(nil), rules.Settings.ExtraExcludes...)
	out.Settings.KeepPatterns = append([]string(nil), rules.Settings.KeepPatterns...)
	return out
}

// normalized 让空列表写成 [] 而不是 null（文件保持与默认同一个形状）。
func (rules *Rules) normalized() *Rules {
	out := rules.clone()
	if out.AlwaysSkippedDirs == nil {
		out.AlwaysSkippedDirs = []string{}
	}
	for index := range out.BuiltinExcludes {
		if out.BuiltinExcludes[index].Patterns == nil {
			out.BuiltinExcludes[index].Patterns = []string{}
		}
	}
	if out.Settings.ExtraExcludes == nil {
		out.Settings.ExtraExcludes = []string{}
	}
	if out.Settings.KeepPatterns == nil {
		out.Settings.KeepPatterns = []string{}
	}
	return out
}

// ParseRules 解析规则 JSON（未知字段、尾随数据都报错）并校验。
func ParseRules(data []byte) (*Rules, error) {
	rules, err := decodeRules(data)
	if err != nil {
		return nil, fmt.Errorf("filehistory: rules: %w", err)
	}
	if err := rules.Validate(); err != nil {
		return nil, err
	}
	return rules, nil
}

// MarshalRules 把规则编成数据文件的样子（缩进两格、规整后的内容）。
func MarshalRules(rules *Rules) ([]byte, error) {
	data, err := json.MarshalIndent(rules.normalized(), "", "  ")
	if err != nil {
		return nil, fmt.Errorf("filehistory: encode rules: %w", err)
	}
	return append(data, '\n'), nil
}

// DefaultRulesJSON 是内置默认规则数据文件的原始字节（一份拷贝）。
func DefaultRulesJSON() []byte {
	return bytes.Clone(defaultRulesJSON)
}
