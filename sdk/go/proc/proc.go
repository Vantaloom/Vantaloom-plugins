// Package proc is the ONLY authorized process spawner across Vantaloom v3's backend
// (statically enforced by `scripts/check-go-boundaries.mjs`).
//
// Guarantees:
//  1. Windows `CREATE_NO_WINDOW`: Zero flashing console black boxes when launching git, rg, MCP servers, or plugins.
//  2. OS Process-Tree Containment: Every child process is bound to a Windows `JobObject` with
//     `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` (or Unix process group `-pgid`), ensuring all descendant grandchildren
//     are terminated atomically when `Close()` / `Kill()` runs or if the host Kernel itself crashes.
package proc

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Spec defines a child process invocation.
type Spec struct {
	Path string
	Args []string
	Dir  string
	Env  []string
	// AllowBreakaway opts into Windows JOB_OBJECT_LIMIT_BREAKAWAY_OK.
	// Defaults to false so child scripts/daemons spawned by external ACP agents CANNOT escape
	// Vantaloom's JobObject via CREATE_BREAKAWAY_FROM_JOB (Windows 10/11 natively supports nested JobObjects).
	AllowBreakaway bool
	// NoConsole leaves out the hidden console a console program gets on Windows, and with it the conhost.exe that serves
	// it. Only for programs that talk over their pipes and start others through this package: a console program started
	// any other way would then open a window of its own.
	NoConsole bool
	// Only user-facing detached GUI processes should receive a visible first window.
	ShowWindow bool
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
}

// ManagedProcess represents a running OS process bound to a tree-kill JobObject / process group.
type ManagedProcess struct {
	pid      int
	waitFn   func() error
	termFn   func() error
	killTree func() error
	// killSince ends the tree's processes started at or after a time, the process itself excepted (Windows: the
	// job's members; nil elsewhere).
	killSince func(since time.Time) (int, error)
	// members lists the tree's processes as the platform keeps them together (Windows: the job's members; nil elsewhere).
	members   func() ([]int, error)
	waitOnce  sync.Once
	waitErr   error
	doneCh    chan struct{}
	closeOnce sync.Once
	// killErr is what tearing the tree down reported (whoever ran it: KillTree, or the exit of the direct child).
	killErr error
}

func (p *ManagedProcess) PID() int {
	return p.pid
}

// MemberPIDs lists the processes of the tree right now, the process itself included, as far as the platform keeps
// them together: on Windows the job's members (also grandchildren whose parent link broke — Git Bash's fork
// emulation). Elsewhere nil, nil: the process group and the parent chain say who belongs (sdk/go/procstat walks them).
// After the process has exited: nil, nil.
func (p *ManagedProcess) MemberPIDs() ([]int, error) {
	if p.members == nil {
		return nil, nil
	}
	select {
	case <-p.doneCh:
		return nil, nil
	default:
	}
	return p.members()
}

// Done returns a channel closed as soon as the process exits.
func (p *ManagedProcess) Done() <-chan struct{} {
	return p.doneCh
}

// Wait blocks until the process exits and returns its exit error (idempotent across callers).
func (p *ManagedProcess) Wait() error {
	<-p.doneCh
	return p.waitErr
}

// KillTree immediately terminates the process AND all of its descendant grandchildren, and returns once they are
// gone (on Windows every process of the job has exited, so none of them still holds a file or a working directory).
// The error says what could not be torn down, also when the exit of the direct child already started the teardown.
func (p *ManagedProcess) KillTree() error {
	p.closeOnce.Do(func() {
		p.killErr = p.killTree()
	})
	<-p.doneCh
	return p.killErr
}

// KillStartedSince ends the processes of the tree that started at or after since, leaving the process itself running,
// and reports how many it ended. On Windows a shell's grandchildren can lose their parent link (Git Bash's fork
// emulation: `sleep` in `bash -c "sleep 30; echo"` outlives a tree kill of the bash) while the job still holds them,
// so a caller that stopped a command this way finds the rest here. Elsewhere killing the command's process group
// already reaches them: 0, nil.
func (p *ManagedProcess) KillStartedSince(since time.Time) (int, error) {
	if p.killSince == nil {
		return 0, nil
	}
	select {
	case <-p.doneCh:
		return 0, nil
	default:
	}
	return p.killSince(since)
}

// GracefulStop sends a polite termination signal (SIGTERM on Unix; stdin/pipe EOF on Windows),
// waits up to `timeout` for clean exit (so child plugins can run `defer Close()`), and then
// unconditionally calls `KillTree()` to reap any remaining descendant processes or OS handles.
func (p *ManagedProcess) GracefulStop(timeout time.Duration) error {
	if p.termFn != nil {
		_ = p.termFn()
	}
	if timeout > 0 {
		timer := time.NewTimer(timeout)
		select {
		case <-p.doneCh:
			timer.Stop()
		case <-timer.C:
		}
	}
	return p.KillTree()
}

// Start launches spec inside a hidden-window OS JobObject / process group bound to ctx.
// Non-`*os.File` stdio streams are bridged via `os.Pipe()` so `cmd.Wait()` returns immediately when the
// direct child PID exits (never deadlocking on pipes inherited by grandchildren!), immediately triggering
// `KillTree()` to reap all grandchildren before draining final output bytes.
func Start(ctx context.Context, spec Spec) (*ManagedProcess, error) {
	platSpec := spec
	if runtime.GOOS == "windows" {
		platSpec.Path, platSpec.Args = UnwrapWindowsCmdShim(platSpec.Path, platSpec.Args)
	}
	var parentCloseAfterStart []*os.File
	var killClosePipes []*os.File
	var copyWG sync.WaitGroup

	cleanupPipes := func() {
		for _, f := range parentCloseAfterStart {
			_ = f.Close()
		}
		for _, f := range killClosePipes {
			_ = f.Close()
		}
	}

	if spec.Stdin != nil {
		if _, isFile := spec.Stdin.(*os.File); !isFile {
			inR, inW, err := os.Pipe()
			if err != nil {
				return nil, err
			}
			platSpec.Stdin = inR
			parentCloseAfterStart = append(parentCloseAfterStart, inR)
			killClosePipes = append(killClosePipes, inW)
			go func(r io.Reader, w *os.File) {
				_, _ = io.Copy(w, r)
				_ = w.Close()
			}(spec.Stdin, inW)
		}
	}

	var sharedOutW *os.File
	if spec.Stdout != nil {
		if _, isFile := spec.Stdout.(*os.File); !isFile {
			outR, outW, err := os.Pipe()
			if err != nil {
				cleanupPipes()
				return nil, err
			}
			platSpec.Stdout = outW
			sharedOutW = outW
			parentCloseAfterStart = append(parentCloseAfterStart, outW)
			copyWG.Add(1)
			go func(w io.Writer, r *os.File) {
				defer copyWG.Done()
				_, _ = io.Copy(w, r)
				_ = r.Close()
			}(spec.Stdout, outR)
		}
	}

	if spec.Stderr != nil {
		if sharedOutW != nil && spec.Stderr == spec.Stdout {
			platSpec.Stderr = sharedOutW
		} else if _, isFile := spec.Stderr.(*os.File); !isFile {
			errR, errW, err := os.Pipe()
			if err != nil {
				cleanupPipes()
				return nil, err
			}
			platSpec.Stderr = errW
			parentCloseAfterStart = append(parentCloseAfterStart, errW)
			copyWG.Add(1)
			go func(w io.Writer, r *os.File) {
				defer copyWG.Done()
				_, _ = io.Copy(w, r)
				_ = r.Close()
			}(spec.Stderr, errR)
		}
	}

	mp, err := startPlatform(platSpec)
	for _, f := range parentCloseAfterStart {
		_ = f.Close()
	}
	if err != nil {
		for _, f := range killClosePipes {
			_ = f.Close()
		}
		copyWG.Wait()
		return nil, err
	}

	go func() {
		waitErr := mp.waitFn()
		// Reap any surviving grandchildren in the JobObject / process group FIRST so inherited stdout/stderr
		// pipe handles close immediately and `copyWG.Wait()` never hangs!
		mp.closeOnce.Do(func() {
			mp.killErr = mp.killTree()
		})
		for _, f := range killClosePipes {
			_ = f.Close()
		}
		copyWG.Wait()
		mp.waitErr = waitErr
		close(mp.doneCh)
	}()

	if ctx != nil {
		go func() {
			select {
			case <-ctx.Done():
				_ = mp.KillTree()
			case <-mp.doneCh:
			}
		}()
	}
	return mp, nil
}

// UnwrapWindowsCmdShim inspects `.cmd` / `.bat` npm & vendor wrapper scripts on Windows and unwraps
// them directly into their underlying native `.exe` or `node.exe <script.js>` invocation whenever possible,
// completely avoiding `cmd.exe /c` shell metacharacter & multiline argument corruption.
func UnwrapWindowsCmdShim(bin string, args []string) (string, []string) {
	trimmed := strings.TrimSpace(bin)
	lower := strings.ToLower(trimmed)
	if !strings.HasSuffix(lower, ".cmd") && !strings.HasSuffix(lower, ".bat") {
		return bin, args
	}
	dir := filepath.Dir(trimmed)
	if raw, err := os.ReadFile(trimmed); err == nil && len(raw) > 0 && len(raw) <= 16*1024 {
		text := string(raw)
		for _, rawLine := range strings.Split(text, "\n") {
			line := strings.TrimSpace(rawLine)
			if line == "" || strings.HasPrefix(strings.ToUpper(line), "REM ") || strings.HasPrefix(line, "@") || strings.HasPrefix(line, ":") {
				continue
			}
			if !strings.Contains(line, "%*") {
				continue
			}
			// Extract quoted tokens containing `%dp0%` or `%~dp0`
			var quoted []string
			rem := line
			for {
				q1 := strings.IndexByte(rem, '"')
				if q1 < 0 {
					break
				}
				q2 := strings.IndexByte(rem[q1+1:], '"')
				if q2 < 0 {
					break
				}
				quoted = append(quoted, rem[q1+1:q1+1+q2])
				rem = rem[q1+1+q2+1:]
			}
			expandDp0 := func(tok string) string {
				s := strings.ReplaceAll(tok, "%dp0%\\", dir+string(filepath.Separator))
				s = strings.ReplaceAll(s, "%dp0%/", dir+string(filepath.Separator))
				s = strings.ReplaceAll(s, "%dp0%", dir+string(filepath.Separator))
				s = strings.ReplaceAll(s, "%~dp0\\", dir+string(filepath.Separator))
				s = strings.ReplaceAll(s, "%~dp0/", dir+string(filepath.Separator))
				s = strings.ReplaceAll(s, "%~dp0", dir+string(filepath.Separator))
				return filepath.Clean(s)
			}
			for _, tok := range quoted {
				lowTok := strings.ToLower(tok)
				if strings.HasSuffix(lowTok, ".exe") && !strings.HasSuffix(lowTok, "\\node.exe") && !strings.HasSuffix(lowTok, "/node.exe") {
					candExe := expandDp0(tok)
					if st, sErr := os.Stat(candExe); sErr == nil && !st.IsDir() {
						return candExe, args
					}
				}
				if strings.HasSuffix(lowTok, ".js") || strings.HasSuffix(lowTok, ".mjs") || strings.HasSuffix(lowTok, ".cjs") {
					candJS := expandDp0(tok)
					if st, sErr := os.Stat(candJS); sErr == nil && !st.IsDir() {
						localNode := filepath.Join(dir, "node.exe")
						if nSt, nErr := os.Stat(localNode); nErr == nil && !nSt.IsDir() {
							return localNode, append([]string{candJS}, args...)
						}
						if pathNode, lErr := exec.LookPath("node.exe"); lErr == nil && pathNode != "" {
							return pathNode, append([]string{candJS}, args...)
						}
						if pathNode, lErr := exec.LookPath("node"); lErr == nil && pathNode != "" {
							return pathNode, append([]string{candJS}, args...)
						}
					}
				}
			}
		}
	}
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = "cmd.exe"
	}
	return comspec, append([]string{"/d", "/s", "/c", bin}, args...)
}

var (
	userBinOnce sync.Once
	userBinDirs []string
)

func cachedUserBinDirs() []string {
	userBinOnce.Do(func() {
		home, _ := os.UserHomeDir()
		seen := make(map[string]struct{}, 16)
		add := func(dir string) {
			dir = strings.TrimSpace(dir)
			if dir == "" {
				return
			}
			clean := filepath.Clean(dir)
			if _, dup := seen[clean]; dup {
				return
			}
			if st, err := os.Stat(clean); err == nil && st.IsDir() {
				seen[clean] = struct{}{}
				userBinDirs = append(userBinDirs, clean)
			}
		}
		if home != "" {
			add(filepath.Join(home, ".local", "bin"))
			add(filepath.Join(home, ".cargo", "bin"))
			add(filepath.Join(home, ".bun", "bin"))
			add(filepath.Join(home, ".volta", "bin"))
			add(filepath.Join(home, ".npm-global", "bin"))
			add(filepath.Join(home, "go", "bin"))
			if runtime.GOOS == "windows" {
				if appData := os.Getenv("APPDATA"); appData != "" {
					add(filepath.Join(appData, "npm"))
				}
				if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
					add(filepath.Join(localAppData, "pnpm"))
					add(filepath.Join(localAppData, "Programs", "Antigravity", "bin"))
					add(filepath.Join(localAppData, "Programs", "cursor", "resources", "app", "bin"))
				}
			} else {
				add("/opt/homebrew/bin")
				add("/usr/local/bin")
			}
		}
	})
	return userBinDirs
}

// ResolveExecutable locates an executable by name across current PATH, common user CLI install directories
// (W-13 GUI minimal-PATH defense), and optional extraDirs without spawning any login shell subprocess.
func ResolveExecutable(name string, extraDirs ...string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", false
	}
	if filepath.IsAbs(name) {
		if st, err := os.Stat(name); err == nil && !st.IsDir() {
			return name, true
		}
		return "", false
	}
	if p, err := exec.LookPath(name); err == nil && p != "" {
		return p, true
	}
	return FindExecutableInDirs(name, append(append([]string{}, extraDirs...), cachedUserBinDirs()...)...)
}

// FindExecutableInDirs looks for name only in dirs, in order (no PATH): on Windows a bare name also matches
// name.exe / .cmd / .bat; elsewhere the file must be executable.
func FindExecutableInDirs(name string, dirs ...string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", false
	}
	var exts []string
	if runtime.GOOS == "windows" {
		if filepath.Ext(name) != "" {
			exts = []string{""}
		} else {
			exts = []string{".exe", ".cmd", ".bat", ""}
		}
	} else {
		exts = []string{""}
	}

	for _, dir := range dirs {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		for _, ext := range exts {
			cand := filepath.Join(dir, name+ext)
			st, err := os.Stat(cand)
			if err != nil || st.IsDir() {
				continue
			}
			if runtime.GOOS != "windows" && st.Mode()&0o111 == 0 {
				continue
			}
			return cand, true
		}
	}
	return "", false
}
