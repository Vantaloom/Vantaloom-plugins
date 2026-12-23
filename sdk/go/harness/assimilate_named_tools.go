package harness

import "strings"

// namedToolTitle is what a Vantaloom tool with a row label of its own works on: the folder, the plugin. The label
// already says what it does with it.
func namedToolTitle(canonicalTool string, input map[string]any) (string, bool) {
	var title string
	switch canonicalTool {
	case addFolderToolName:
		title = firstMapString(input, "path")
		if machine := firstMapString(input, "machine"); machine != "" && title != "" {
			title += " · " + machine
		}
	case findPluginsToolName:
		title = firstMapString(input, "query")
	case installPluginToolName:
		title = firstMapString(input, "plugin_id")
	case debugPluginToolName:
		action := firstMapString(input, "action")
		on := firstNonEmptyStr(firstMapString(input, "directory"), firstMapString(input, "plugin_id"))
		if method := firstMapString(input, "method"); method != "" {
			on = strings.TrimSpace(on + " " + method)
		}
		title = strings.TrimSpace(action + " " + on)
	default:
		return "", false
	}
	return truncateRunes(strings.Join(strings.Fields(title), " "), 160), true
}
