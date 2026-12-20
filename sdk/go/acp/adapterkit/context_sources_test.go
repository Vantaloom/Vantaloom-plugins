package adapterkit

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanSkillsReadsFrontMatter(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pdf", "SKILL.md"), "---\nname: pdf-tools\ndescription: \"Read and fill PDFs\"\n---\n# body\n")
	writeFile(t, filepath.Join(root, "folded", "SKILL.md"), "---\r\ndescription: >\r\n  Line one\r\n  line two\r\nother: x\r\n---\r\n")
	writeFile(t, filepath.Join(root, "no-skill", "README.md"), "x")
	writeFile(t, filepath.Join(root, ".system", "hidden", "SKILL.md"), "---\nname: hidden\n---\n")

	got := ScanSkills(root, "user", AllTrackModes)
	if len(got) != 2 {
		t.Fatalf("skills = %v", got)
	}
	byName := map[string]string{}
	for _, s := range got {
		byName[s.GetName()] = s.GetDescription()
		if s.GetKind() != SourceSkill || s.GetScope() != "user" || len(s.GetModes()) != 3 {
			t.Fatalf("skill = %+v", s)
		}
	}
	if byName["pdf-tools"] != "Read and fill PDFs" || byName["folded"] != "Line one line two" {
		t.Fatalf("descriptions = %v", byName)
	}
	if ScanSkills(filepath.Join(root, "missing"), "user", AllTrackModes) != nil {
		t.Fatal("missing root must list nothing")
	}
}

func TestScanMarkdownFilesWalksNonHiddenFolders(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.md"), "a")
	writeFile(t, filepath.Join(dir, "sub", "b.MD"), "b")
	writeFile(t, filepath.Join(dir, ".git", "c.md"), "c")
	writeFile(t, filepath.Join(dir, "d.txt"), "d")
	if got := ScanMarkdownFiles(SourceInstructions, dir, "user", OfficialTrackOnly); len(got) != 2 {
		t.Fatalf("files = %v", got)
	}
}

func TestMCPAddressForDisplayDropsSecrets(t *testing.T) {
	if got := MCPAddressForDisplay("https://user:pw@mcp.example.com/sse?key=secret"); got != "https://mcp.example.com/sse" {
		t.Fatalf("got %q", got)
	}
	if got := MCPAddressForDisplay("not a url"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestRuleFileSourceReportsWritableAndExistence(t *testing.T) {
	dir := t.TempDir()
	missing := RuleFileSource(filepath.Join(dir, "CLAUDE.md"), "user", AllTrackModes)
	if missing == nil || !missing.GetWritable() || missing.GetExists() || missing.GetName() != "CLAUDE.md" {
		t.Fatalf("missing rule source = %+v", missing)
	}
	presentPath := filepath.Join(dir, "AGENTS.md")
	writeFile(t, presentPath, "# rules\n")
	present := RuleFileSource(presentPath, "user", AllTrackModes)
	if present == nil || !present.GetWritable() || !present.GetExists() {
		t.Fatalf("present rule source = %+v", present)
	}
}

func TestScrubMCPVariablesKeepsEnvRefsAndScrubsLiterals(t *testing.T) {
	safe, secrets := ScrubMCPVariables(map[string]string{
		"GITHUB_TOKEN":  "${GITHUB_TOKEN}",
		"ENV_PREF":      "${env:MY_VAR}",
		"Authorization": "Bearer ${API_KEY}",
		"FALLBACK_LEAK": "${API_KEY:-sk-live-12345}",
		"RAW_SECRET":    "sk-live-99999",
		"EMPTY_VAL":     "",
	})
	if len(safe) != 3 || safe["GITHUB_TOKEN"] != "${GITHUB_TOKEN}" || safe["ENV_PREF"] != "${env:MY_VAR}" || safe["Authorization"] != "Bearer ${API_KEY}" {
		t.Fatalf("safe = %v", safe)
	}
	if len(secrets) != 3 || secrets[0] != "EMPTY_VAL" || secrets[1] != "FALLBACK_LEAK" || secrets[2] != "RAW_SECRET" {
		t.Fatalf("secrets = %v", secrets)
	}
}
