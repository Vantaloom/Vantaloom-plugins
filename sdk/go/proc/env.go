package proc

import (
	"os"
	"runtime"
	"strings"
)

// PrependPathEnv prepends dir to PATH (matching existing case-insensitive "Path"/"PATH" entry on Windows)
// without creating duplicate PATH keys that confuse child processes on Windows.
func PrependPathEnv(env []string, dir string) []string {
	cleanDir := strings.TrimSpace(dir)
	if cleanDir == "" {
		return env
	}
	sep := string(os.PathListSeparator)
	out := make([]string, len(env))
	copy(out, env)
	for i, kv := range out {
		eq := strings.IndexByte(kv, '=')
		if eq <= 0 {
			continue
		}
		k := kv[:eq]
		if strings.EqualFold(k, "PATH") {
			cur := kv[eq+1:]
			if cur == "" {
				out[i] = k + "=" + cleanDir
			} else {
				out[i] = k + "=" + cleanDir + sep + cur
			}
			return out
		}
	}
	return append(out, "PATH="+cleanDir)
}

// SetEnvVar sets or replaces key=value in env (matching case-insensitively on Windows for standard keys, exact otherwise).
func SetEnvVar(env []string, key, value string) []string {
	cleanKey := strings.TrimSpace(key)
	if cleanKey == "" {
		return env
	}
	out := make([]string, len(env))
	copy(out, env)
	for i, kv := range out {
		eq := strings.IndexByte(kv, '=')
		if eq <= 0 {
			continue
		}
		match := kv[:eq] == cleanKey
		if runtime.GOOS == "windows" {
			match = strings.EqualFold(kv[:eq], cleanKey)
		}
		if match {
			out[i] = kv[:eq] + "=" + value
			if runtime.GOOS != "windows" {
				out[i] = cleanKey + "=" + value
			}
			return out
		}
	}
	return append(out, cleanKey+"="+value)
}
