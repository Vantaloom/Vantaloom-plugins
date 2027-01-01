// Package diagnostic maps potentially sensitive failures to fixed, searchable causes.
package diagnostic

import "strings"

// Order matters. Prefer the specific cause to a wrapper's generic status.
var causes = []struct {
	id      string
	matches []string
}{
	{"git_not_repository", []string{"not a git repository", "不是 git 仓库"}},
	{"git_not_registered", []string{"git-repos: repository not registered"}},
	{"git_ownership", []string{"dubious ownership", "safe.directory"}},
	{"git_conflict", []string{"would be overwritten", "merge conflict", "non-fast-forward"}},
	{"git_locked", []string{"index.lock", "cannot lock ref"}},
	{"git_auth", []string{"could not read username", "authentication failed", "repository not found"}},
	{"git_missing", []string{"找不到 git", "git: executable file not found", "未安装 git", "git 未安装"}},
	{"not_directory", []string{"not a directory", "directory name is invalid", "目录名无效", "不是目录"}},
	{"not_found", []string{"no such file", "cannot find the file", "找不到指定的文件", "does not exist"}},
	{"disk_full", []string{"no space left", "disk full", "磁盘空间不足"}},
	{"file_busy", []string{"being used by another process", "sharing violation", "文件被占用"}},
	{"permission", []string{"permission denied", "access is denied", "拒绝访问", "主账号", "没有权限"}},
	{"signature", []string{"签名", "signature verification"}},
	{"checksum", []string{"摘要不", "校验失败", "checksum", "sha256"}},
	{"dependency", []string{"依赖", "unsatisfied inject", "capability provider unavailable"}},
	{"offline", []string{"离线", "offline"}},
	{"dns", []string{"no such host", "could not resolve", "name resolution"}},
	{"certificate", []string{"certificate", "x509", "证书"}},
	{"timeout", []string{"timeout", "timed out", "deadline exceeded", "超时"}},
	{"connection_refused", []string{"connection refused", "actively refused", "failed to connect"}},
	{"connection_reset", []string{"connection reset", "broken pipe", "unexpected eof", "连接中断"}},
	{"http_401", []string{"401 unauthorized", "http 401", "状态码 401"}},
	{"http_403", []string{"403 forbidden", "http 403", "状态码 403"}},
	{"http_429", []string{"too many requests", "http 429", "限流"}},
	{"type_error", []string{"typeerror", "is not a function"}},
	{"reference_error", []string{"referenceerror", "is not defined"}},
	{"syntax_error", []string{"syntaxerror", "invalid character", "unexpected token"}},
	{"git", []string{"git ", "git:", "git："}},
	{"subprocess", []string{"exit status", "exit code", "进程退出"}},
}

// Reason never returns input text, even for unknown formats or arbitrary tool output.
func Reason(message string) string {
	text := strings.ToLower(message[:min(4096, len(message))])
	for _, cause := range causes {
		if text == cause.id {
			return cause.id
		}
		for _, token := range cause.matches {
			if strings.Contains(text, token) {
				return cause.id
			}
		}
	}
	return "unknown"
}
