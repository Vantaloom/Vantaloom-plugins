package proc

import (
	"runtime"
	"sort"
	"strings"
)

// MergeLaunchEnv supplies a unique, sorted environment block even for ConPTY,
// where duplicate keys can otherwise leave inherited proxies in effect.
func MergeLaunchEnv(base, override []string) []string {
	entries := map[string]string{}
	for _, group := range [][]string{base, override} {
		for _, item := range group {
			if item == "" {
				continue
			}
			idx := strings.IndexByte(item[1:], '=') + 1
			if idx < 1 {
				continue
			}
			key := item[:idx]
			if runtime.GOOS == "windows" {
				key = strings.ToUpper(key)
			}
			if strings.EqualFold(key, "VTL_INTERNAL_TOKEN") {
				continue
			}
			entries[key] = item
		}
	}
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, entries[k])
	}
	return out
}
