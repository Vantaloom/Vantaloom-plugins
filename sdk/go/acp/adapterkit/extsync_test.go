package adapterkit

import "testing"

func TestSlugifyExternalNameAndDisambiguation(t *testing.T) {
	if got := SlugifyExternalName("github"); got != "github" {
		t.Fatalf("pure ASCII changed: got %q", got)
	}
	if got := SlugifyExternalName("My_Skill.v2"); got != "my-skill-v2" {
		t.Fatalf("ASCII punctuation normalization failed: got %q", got)
	}

	cn1 := SlugifyExternalName("代码审查")
	cn2 := SlugifyExternalName("安全审计")
	if cn1 == "" || cn2 == "" || cn1 == cn2 {
		t.Fatalf("expected distinct non-empty slugs for Chinese names, got %q and %q", cn1, cn2)
	}

	mix1 := SlugifyExternalName("mcp-代码审查")
	mix2 := SlugifyExternalName("mcp-安全审计")
	if mix1 == "mcp" || mix2 == "mcp" || mix1 == mix2 {
		t.Fatalf("expected mixed ASCII+Unicode names not to collapse to 'mcp', got %q and %q", mix1, mix2)
	}

	dis := DisambiguatedExternalName("github", "claude-code", true, nil)
	if dis != "github--claude-code" {
		t.Fatalf("expected github--claude-code, got %q", dis)
	}

	if base := ResolveBaseRuntimeID("custom-profile-id", "claude-code"); base != "claude-code" {
		t.Fatalf("expected explicit base_runtime_id to win, got %q", base)
	}
	if base := ResolveBaseRuntimeID("codex--fast", ""); base != "codex" {
		t.Fatalf("expected -- convention fallback, got %q", base)
	}
}
