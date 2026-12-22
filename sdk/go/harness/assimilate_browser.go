package harness

import (
	"fmt"
	"strings"
)

// The browser plugin's agent tools (`vantaloom_browser_*`, standalone repo plugin-browser) become one「浏览」row each. The title is
// the agent's `purpose` when it gave one, else `<verb> <target>` built from the arguments; the workbench turns the
// leading English verb into the user's language (conversation-flow browserCategoryAction).

const browserToolPrefix = "vantaloom_browser_"

func isBrowserToolName(lower string) bool {
	return strings.HasPrefix(lower, browserToolPrefix)
}

var browserActVerbs = map[string]string{
	"press": "click", "set_text": "type", "press_key": "key", "select": "select", "hover": "hover", "focus": "focus", "scroll": "scroll",
}

func browserDisplayURL(raw string) string {
	s := strings.TrimSpace(raw)
	for _, p := range []string{"https://", "http://"} {
		s = strings.TrimPrefix(s, p)
	}
	return truncateRunes(strings.TrimSuffix(s, "/"), 60)
}

func browserQuoted(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return fmt.Sprintf(" %q", truncateRunes(s, 40))
}

// browserToolTitle is the row title of one browser tool call ("" when nothing better than the tool name is known).
func browserToolTitle(tool string, in map[string]any) string {
	if p := firstMapString(in, "purpose"); p != "" {
		return truncateRunes(p, 40)
	}
	switch strings.TrimPrefix(strings.ToLower(tool), browserToolPrefix) {
	case "open":
		if u := firstMapString(in, "url"); u != "" {
			return "open " + browserDisplayURL(u)
		}
		if q := firstMapString(in, "query"); q != "" {
			return "search " + truncateRunes(q, 60)
		}
		return "open"
	case "navigate":
		if u := firstMapString(in, "url"); u != "" {
			return "navigate " + browserDisplayURL(u)
		}
		if a := firstMapString(in, "action"); a != "" {
			return a
		}
		return "navigate"
	case "inspect":
		if d, _ := in["diff"].(bool); d {
			return "diff"
		}
		var parts []string
		for _, k := range []string{"role", "name", "text", "state"} {
			if v := firstMapString(in, k); v != "" {
				parts = append(parts, v)
			}
		}
		if len(parts) > 0 {
			return "query " + truncateRunes(strings.Join(parts, " "), 60)
		}
		return "inspect"
	case "act":
		if steps := firstMapSlice(in, "steps"); len(steps) > 0 {
			first, _ := steps[0].(map[string]any)
			title := strings.TrimSpace(browserActVerbs[firstMapString(first, "operation")] + " " + firstMapString(first, "reference"))
			if len(steps) > 1 {
				title += fmt.Sprintf(" (+%d)", len(steps)-1)
			}
			return title
		}
		verb := browserActVerbs[firstMapString(in, "operation")]
		if verb == "" {
			verb = "act"
		}
		title := strings.TrimSpace(verb + " " + firstMapString(in, "reference"))
		if verb == "type" || verb == "key" || verb == "select" {
			title += browserQuoted(firstMapString(in, "text"))
		}
		return title
	case "input":
		acts := firstMapSlice(in, "actions")
		if len(acts) == 0 {
			return "input"
		}
		first, _ := acts[0].(map[string]any)
		title := ""
		switch a := firstMapString(first, "action"); a {
		case "click", "double_click", "right_click":
			title = "click"
			if c := firstMapSlice(first, "coordinate"); len(c) == 2 {
				x, _ := anyToInt(c[0])
				y, _ := anyToInt(c[1])
				title += fmt.Sprintf(" %d,%d", x, y)
			}
		case "type", "key":
			title = a + browserQuoted(firstMapString(first, "text"))
		case "scroll":
			title = strings.TrimSpace("scroll " + firstMapString(first, "scroll_direction"))
		default:
			title = a
		}
		if len(acts) > 1 {
			title += fmt.Sprintf(" (+%d)", len(acts)-1)
		}
		return title
	case "screenshot":
		return "screenshot"
	case "wait":
		if t := firstMapString(in, "text", "text_gone", "url_contains"); t != "" {
			return "wait" + browserQuoted(t)
		}
		return "wait"
	case "dialog":
		if ok, _ := in["accept"].(bool); ok {
			return "dialog accept"
		}
		return "dialog dismiss"
	case "pages":
		return "pages"
	case "close":
		if keep, _ := in["keep_open"].(bool); keep {
			return strings.TrimSpace("release " + firstMapString(in, "page_id"))
		}
		return strings.TrimSpace("close " + firstMapString(in, "page_id"))
	case "request_login":
		return strings.TrimSpace("login " + firstMapString(in, "site"))
	case "console":
		// H4: with `expression` it runs JavaScript in the page; the row reads as that script's first line.
		if expr := strings.TrimSpace(firstMapString(in, "expression")); expr != "" {
			return "eval " + truncateRunes(strings.TrimSpace(strings.SplitN(expr, "\n", 2)[0]), 80)
		}
		return "console"
	}
	return ""
}
