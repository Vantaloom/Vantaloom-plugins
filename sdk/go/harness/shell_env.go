package harness

import (
	"os"
	"runtime"
	"strings"
	"sync"

	"vantaloom.dev/sdk/go/proc"
)

// commandShell is the shell `vantaloom_exec` runs commands through on this machine.
type commandShell struct {
	kind string // "pwsh" | "powershell" | "cmd" | "bash" | "sh"
	path string
}

var (
	shellOnce     sync.Once
	resolvedShell commandShell
)

// detectCommandShell picks the shell once: pwsh → Windows PowerShell → cmd on Windows, bash → sh elsewhere.
func detectCommandShell() commandShell {
	shellOnce.Do(func() {
		if runtime.GOOS == "windows" {
			if p, ok := proc.ResolveExecutable("pwsh.exe"); ok {
				resolvedShell = commandShell{kind: "pwsh", path: p}
				return
			}
			if p, ok := proc.ResolveExecutable("powershell.exe"); ok {
				resolvedShell = commandShell{kind: "powershell", path: p}
				return
			}
			comspec := os.Getenv("ComSpec")
			if comspec == "" {
				comspec = "cmd.exe"
			}
			resolvedShell = commandShell{kind: "cmd", path: comspec}
			return
		}
		if p, ok := proc.ResolveExecutable("bash"); ok {
			resolvedShell = commandShell{kind: "bash", path: p}
			return
		}
		resolvedShell = commandShell{kind: "sh", path: "/bin/sh"}
	})
	return resolvedShell
}

// PowerShell writes to a redirected stdout (and decodes native programs' output) with [Console]::OutputEncoding,
// which defaults to the OEM code page (936 on Chinese Windows): non-ASCII paths and text would reach us as
// GBK bytes. Switch it to UTF-8 before the user's command runs.
const powershellUTF8Prelude = "[Console]::OutputEncoding=[System.Text.UTF8Encoding]::new($false);" +
	"[Console]::InputEncoding=[System.Text.UTF8Encoding]::new($false);" +
	"$OutputEncoding=[System.Text.UTF8Encoding]::new($false);"

// shellInvocation returns the program and arguments that run `command` through this machine's shell with
// UTF-8 output.
func shellInvocation(command string) (string, []string) {
	sh := detectCommandShell()
	switch sh.kind {
	case "pwsh", "powershell":
		return sh.path, []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", powershellUTF8Prelude + command}
	case "cmd":
		// chcp 65001 makes cmd built-ins and console programs emit UTF-8.
		return sh.path, []string{"/d", "/s", "/c", "chcp 65001 >nul & " + command}
	case "bash":
		return sh.path, []string{"-lc", command}
	default:
		return sh.path, []string{"-c", command}
	}
}

// utf8ChildEnv makes interpreters and CLI tools in the child process emit UTF-8, without overriding anything
// the user configured explicitly.
func utf8ChildEnv(env []string) []string {
	has := func(key string) (string, bool) {
		prefix := key + "="
		for i := len(env) - 1; i >= 0; i-- {
			if runtime.GOOS == "windows" {
				if len(env[i]) >= len(prefix) && strings.EqualFold(env[i][:len(prefix)], prefix) {
					return env[i][len(prefix):], true
				}
			} else if strings.HasPrefix(env[i], prefix) {
				return env[i][len(prefix):], true
			}
		}
		return "", false
	}
	add := func(key, value string) {
		if _, ok := has(key); !ok {
			env = append(env, key+"="+value)
		}
	}
	add("PYTHONUTF8", "1")
	add("PYTHONIOENCODING", "utf-8")
	if runtime.GOOS != "windows" {
		// The effective character type comes from LC_ALL, else LC_CTYPE, else LANG. Only step in when none of
		// them names a UTF-8 locale (e.g. a service started with LANG=C).
		effective := ""
		for _, key := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
			if v, ok := has(key); ok && v != "" {
				effective = v
				break
			}
		}
		lower := strings.ToLower(effective)
		if !strings.Contains(lower, "utf-8") && !strings.Contains(lower, "utf8") {
			locale := "C.UTF-8"
			if runtime.GOOS == "darwin" {
				locale = "en_US.UTF-8"
			}
			if _, ok := has("LC_ALL"); ok {
				env = append(env, "LC_ALL="+locale)
			} else {
				env = append(env, "LC_CTYPE="+locale)
			}
		}
	}
	return env
}

// CommandShellHint describes, for the `vantaloom_exec` tool description, which shell commands run in here and
// the syntax mistakes that commonly fail in it.
func CommandShellHint() string {
	switch detectCommandShell().kind {
	case "pwsh":
		return "Commands run in PowerShell 7 (pwsh) on Windows: use PowerShell syntax, e.g. `Get-ChildItem -Force` (not `ls -la`), `Remove-Item -Recurse -Force` (not `rm -rf`), `$env:NAME` (not `$NAME`), `Get-Content` (not `cat -n`); chain with `;` or `&&`."
	case "powershell":
		return "Commands run in Windows PowerShell 5.1 on Windows: use PowerShell syntax, e.g. `Get-ChildItem -Force` (not `ls -la`), `Remove-Item -Recurse -Force` (not `rm -rf`), `$env:NAME` (not `$NAME`); chain with `;` (`&&` is not supported in 5.1)."
	case "cmd":
		return "Commands run in cmd.exe on Windows: use cmd syntax (`dir /a`, `del`, `%NAME%`), not POSIX commands."
	case "bash":
		return "Commands run in bash (`bash -lc`)."
	default:
		return "Commands run in /bin/sh (POSIX sh, no bash-only syntax)."
	}
}
