package pluginapi

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// Access 写明插件的哪些方法只给谁用，在 plugin.json 的 access 里声明。键是完整路径，以 / 结尾的管住它下面的全部方法，
// 最长的键说了算；值是能调用的几种来源。没写到的方法谁都能调用。底座自己不受限制。
//
//	"access": {
//	  "/vantaloom.plugins.demo.v1.DemoService/Pair": ["pages", "plugins"],
//	  "/vantaloom.plugins.demo.v1.DemoInternalService/": ["plugins"]
//	}
type Access map[string][]string

// 来源。除了这几个，还可以写授权的名字（Grant…），只有本机声明了它的插件能调用。
const (
	CallerPages   = "pages"   // 工作台页面，和本机上没有凭据的程序
	CallerPlugins = "plugins" // 本机的插件
	CallerPeers   = "peers"   // 连着的别的机器
)

// Allows 判断有这些身份的来源能不能调用 rawPath。
func (a Access) Allows(rawPath string, callers []string) bool {
	for _, p := range []string{rawPath, path.Clean("/" + strings.TrimLeft(rawPath, "/"))} {
		if allowed, ok := a.rule(p); ok && !slices.ContainsFunc(callers, func(c string) bool { return slices.Contains(allowed, c) }) {
			return false
		}
	}
	return true
}

func (a Access) rule(p string) (allowed []string, ok bool) {
	longest := -1
	for key, callers := range a {
		if len(key) > longest && (p == key || strings.HasSuffix(key, "/") && (strings.HasPrefix(p, key) || p == strings.TrimSuffix(key, "/"))) {
			longest, allowed, ok = len(key), callers, true
		}
	}
	return allowed, ok
}

// Check 报告写错的规则。写错的来源谁也对不上，会让方法没人能调用。
func (a Access) Check() error {
	known := []string{
		CallerPages, CallerPlugins, CallerPeers,
		GrantPeerIngress, GrantToolApproval, GrantConversationRollback, GrantRunSnapshots, GrantDaemon, GrantHubMachines,
	}
	for key, callers := range a {
		if !strings.HasPrefix(key, "/") || path.Clean(key) != strings.TrimSuffix(key, "/") {
			return fmt.Errorf("access 里的路径 %q 要写成 /服务/方法 或 /服务/", key)
		}
		for _, caller := range callers {
			if !slices.Contains(known, caller) {
				return fmt.Errorf("access 里 %s 的 %q 不是认识的来源", key, caller)
			}
		}
	}
	return nil
}
