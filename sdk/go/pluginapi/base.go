package pluginapi

import (
	"slices"
	"strings"
)

// base 是底座自己的插件：没有它们就装不了、更新不了别的插件，也出不了问题时的救援界面。它们只随 Vantaloom 一起更新，
// 市场不显示也不安装，外来的包不许用这些 id。界面那部分的目录在 scripts/base-plugins.mjs，两边由工作台的 check:plugins 核对。
var base = []string{
	"core.settings",
	"core.plugin-market",
	"builtin.account",
	"builtin.network-proxy",
	"builtin.downloads",
	"core.workbench-shell",
	"core.sidebar",
	"core.tabs",
	"core.companion",
	"core.drag-drop",
	"core.updater",
	"builtin.system-health",
	"builtin.titlebar-search",
	"builtin.extensions",
	"builtin.help",
	"builtin.appearance",
	"builtin.brand-loader",
}

// IsBase 说明这个 id 是不是底座自己的插件。
func IsBase(id string) bool { return slices.Contains(base, strings.ToLower(strings.TrimSpace(id))) }
