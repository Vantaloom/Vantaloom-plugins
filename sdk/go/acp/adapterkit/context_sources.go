package adapterkit

// Read-only helpers for Spec.ListContextSources: each adapter knows where its agent looks for skills, instruction /
// memory files and MCP servers, and which connection modes see each location (outside the official subscription
// Vantaloom gives some agents an isolated home, so their user-level files are not read there). These helpers only
// report what exists on disk — a missing directory or file is absent from the list, never invented.

import (
	"bufio"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	acphostv1 "vantaloom.dev/proto/gen/vantaloom/plugins/acp_host/v1"
)

// Context source kinds (AgentContextSource.kind).
const (
	SourceSkill        = "skill"
	SourceInstructions = "instructions"
	SourceMemory       = "memory"
	SourceMCP          = "mcp"
)

var (
	// AllTrackModes: the agent reads the location in every connection mode.
	AllTrackModes = []acphostv1.AgentTrackMode{
		acphostv1.AgentTrackMode_AGENT_TRACK_MODE_OFFICIAL_SUBSCRIPTION,
		acphostv1.AgentTrackMode_AGENT_TRACK_MODE_DIRECT_ENDPOINT,
		acphostv1.AgentTrackMode_AGENT_TRACK_MODE_CUSTOM_GATEWAY,
	}
	// OfficialTrackOnly: only the official subscription mode runs the agent on the user's own home.
	OfficialTrackOnly = []acphostv1.AgentTrackMode{acphostv1.AgentTrackMode_AGENT_TRACK_MODE_OFFICIAL_SUBSCRIPTION}
)

const maxSkillDescriptionRunes = 400

// ScanSkills lists the skills under root: every <root>/<dir>/SKILL.md, named and described by its YAML front matter
// (the Agent Skills format Claude Code, Codex and Antigravity share; the directory name when the front matter has
// no name). Hidden directories (".system" …) are skipped.
func ScanSkills(root, scope string, modes []acphostv1.AgentTrackMode) []*acphostv1.AgentContextSource {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []*acphostv1.AgentContextSource
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		path := filepath.Join(root, e.Name(), "SKILL.md")
		if st, err := os.Stat(path); err != nil || st.IsDir() {
			continue
		}
		name, desc := ReadSkillFrontMatter(path)
		if name == "" {
			name = e.Name()
		}
		out = append(out, &acphostv1.AgentContextSource{
			Kind: SourceSkill, Name: name, Path: path, Scope: scope, Description: desc, Modes: slices.Clone(modes), Exists: true,
		})
	}
	return out
}

// FileSource returns the file as a source when it exists, nil otherwise. The name is the file's base name.
func FileSource(kind, path, scope string, modes []acphostv1.AgentTrackMode) *acphostv1.AgentContextSource {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return nil
	}
	return &acphostv1.AgentContextSource{
		Kind: kind, Name: filepath.Base(path), Path: path, Scope: scope, Modes: slices.Clone(modes), Exists: true,
	}
}

// RuleFileSource declares an agent's writable user-level instruction file (e.g. ~/.claude/CLAUDE.md,
// ~/.codex/AGENTS.md, ~/.gemini/GEMINI.md) whether or not it has been created on disk yet, so the Rules settings page
// can view, edit, or create it in place.
func RuleFileSource(path, scope string, modes []acphostv1.AgentTrackMode) *acphostv1.AgentContextSource {
	st, err := os.Stat(path)
	exists := err == nil && !st.IsDir()
	return &acphostv1.AgentContextSource{
		Kind:     SourceInstructions,
		Name:     filepath.Base(path),
		Path:     path,
		Scope:    scope,
		Modes:    slices.Clone(modes),
		Writable: true,
		Exists:   exists,
	}
}

// plainEnvReferencePattern matches a safe pure environment variable reference (alone or after Bearer/Basic/Token),
// mirroring t3code AgentMcpServers.ts: any fallback (`${TOKEN:-sk-...}`) or inline literal secret is rejected so
// secrets written in external agent configs are never copied out.
var plainEnvReferencePattern = regexp.MustCompile(`^(?:(?:Bearer|Basic|Token) )?\$\{(?:env:)?[A-Za-z_][A-Za-z0-9_]*\}$`)

// IsSafeMCPVariableReference reports whether val is a pure `${VAR}` (or `Bearer ${VAR}`) reference containing no
// literal secret material.
func IsSafeMCPVariableReference(val string) bool {
	return plainEnvReferencePattern.MatchString(strings.TrimSpace(val))
}

// ScrubMCPVariables splits an external MCP server's env or headers map into safe `${VAR}` references (kept) and
// sorted key names whose literal values were scrubbed (requiring the user to refill them in Vantaloom).
func ScrubMCPVariables(raw map[string]string) (safe map[string]string, secretKeys []string) {
	for k, v := range raw {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		if IsSafeMCPVariableReference(v) {
			if safe == nil {
				safe = make(map[string]string)
			}
			safe[key] = strings.TrimSpace(v)
		} else {
			secretKeys = append(secretKeys, key)
		}
	}
	slices.Sort(secretKeys)
	return safe, secretKeys
}

// ScanMarkdownFiles lists the *.md files under dir and its non-hidden subdirectories (rules folders, memory folders).
func ScanMarkdownFiles(kind, dir, scope string, modes []acphostv1.AgentTrackMode) []*acphostv1.AgentContextSource {
	var out []*acphostv1.AgentContextSource
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(d.Name()), ".md") {
			out = AppendSource(out, FileSource(kind, path, scope, modes))
		}
		return nil
	})
	return out
}

// MCPAddressForDisplay keeps an MCP server address's scheme, host and path — query strings and user info may carry
// keys.
func MCPAddressForDisplay(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + u.EscapedPath()
}

// AppendSource appends s when it is not nil.
func AppendSource(list []*acphostv1.AgentContextSource, s *acphostv1.AgentContextSource) []*acphostv1.AgentContextSource {
	if s == nil {
		return list
	}
	return append(list, s)
}

// ReadSkillFrontMatter reads name and description from a SKILL.md's leading "---" YAML block. Plain, quoted and
// folded (">" / "|") scalar values are understood; anything else is left empty.
func ReadSkillFrontMatter(path string) (name, description string) {
	f, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	if !sc.Scan() || strings.TrimSpace(strings.TrimPrefix(sc.Text(), string(rune(0xFEFF)))) != "---" {
		return "", ""
	}
	var lines []string
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if strings.TrimSpace(line) == "---" {
			break
		}
		lines = append(lines, line)
	}
	name = frontMatterScalar(lines, "name")
	description = frontMatterScalar(lines, "description")
	if r := []rune(description); len(r) > maxSkillDescriptionRunes {
		description = string(r[:maxSkillDescriptionRunes]) + "…"
	}
	return name, description
}

func frontMatterScalar(lines []string, key string) string {
	for i, line := range lines {
		if line == "" || line[0] == ' ' || line[0] == '\t' {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(k) != key {
			continue
		}
		v = strings.TrimSpace(v)
		if v == ">" || v == "|" || v == ">-" || v == "|-" || v == "" {
			var parts []string
			for _, next := range lines[i+1:] {
				if next != "" && next[0] != ' ' && next[0] != '\t' {
					break
				}
				if t := strings.TrimSpace(next); t != "" {
					parts = append(parts, t)
				}
			}
			return strings.Join(parts, " ")
		}
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		return v
	}
	return ""
}
