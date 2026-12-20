package harness

import (
	"encoding/json"
	"testing"

	"vantaloom.dev/sdk/go/acp"
)

func TestAssimilateBrowserToolRows(t *testing.T) {
	cases := []struct {
		tool  string
		input string
		title string
	}{
		{"mcp__vantaloom__vantaloom_browser_open", `{"url":"https://example.com/docs/"}`, "open example.com/docs"},
		{"mcp_vantaloom_vantaloom_browser_open", `{"query":"vantaloom release notes"}`, "search vantaloom release notes"},
		{"vantaloom_browser_navigate", `{"action":"back"}`, "back"},
		{"vantaloom_browser_inspect", `{}`, "inspect"},
		{"vantaloom_browser_inspect", `{"role":"button","text":"Save"}`, "query button Save"},
		{"vantaloom_browser_inspect", `{"diff":true}`, "diff"},
		{"vantaloom_browser_act", `{"reference":"@e12","operation":"press"}`, "click @e12"},
		{"vantaloom_browser_act", `{"reference":"@e3","operation":"set_text","text":"a@b.c"}`, `type @e3 "a@b.c"`},
		{"vantaloom_browser_act", `{"steps":[{"reference":"@e3","operation":"set_text","text":"x"},{"reference":"@e9","operation":"press"}]}`, "type @e3 (+1)"},
		{"vantaloom_browser_act", `{"reference":"@e1","operation":"press","purpose":"点击登录"}`, "点击登录"},
		{"vantaloom_browser_input", `{"actions":[{"action":"click","coordinate":[120,340]}]}`, "click 120,340"},
		{"vantaloom_browser_screenshot", `{}`, "screenshot"},
		{"vantaloom_browser_wait", `{"text":"Done"}`, `wait "Done"`},
		{"vantaloom_browser_dialog", `{"accept":true}`, "dialog accept"},
		{"vantaloom_browser_close", `{"page_id":"page-3","keep_open":true}`, "release page-3"},
		{"vantaloom_browser_request_login", `{"site":"github.com","reason":"r"}`, "login github.com"},
		{"vantaloom_browser_pages", `{}`, "pages"},
		{"vantaloom_browser_console", `{}`, "console"},
		{"vantaloom_browser_console", `{"expression":"document.title\nmore()"}`, "eval document.title"},
	}
	for _, c := range cases {
		ev := AssimilateToolUpdate(acp.NormalizedUpdate{
			ToolCallID: "tc-1",
			Meta:       map[string]any{"toolName": c.tool},
			RawInput:   json.RawMessage(c.input),
			Status:     "in_progress",
		}, "", "", "", 0, 0, "", nil)
		if ev.FlowKind != "browser" || ev.ActionLabel != "浏览" {
			t.Fatalf("%s: kind %q label %q", c.tool, ev.FlowKind, ev.ActionLabel)
		}
		if ev.Title != c.title {
			t.Fatalf("%s %s: title %q want %q", c.tool, c.input, ev.Title, c.title)
		}
		if ev.CanonicalTool != UnwrapVendorToolName(c.tool) {
			t.Fatalf("%s: canonical %q", c.tool, ev.CanonicalTool)
		}
	}
}
