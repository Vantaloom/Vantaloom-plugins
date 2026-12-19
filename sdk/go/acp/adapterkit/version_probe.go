package adapterkit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"vantaloom.dev/sdk/go/proc"
)

// L42: an agent program's version is asked once per program (path, size, modification time) and kept for the life
// of the adapter process; DescribeAdapter only reads the cache (it waits briefly for a first answer), launches and
// installs wait for a real answer.

var versionPattern = regexp.MustCompile(`\d+\.\d+\.\d+(?:-[0-9A-Za-z][0-9A-Za-z.\-]*)?`)

// ParseVersion is the first `x.y.z[-pre]` in a program's version output ("" = none).
func ParseVersion(out string) string {
	return versionPattern.FindString(out)
}

// CompareVersions compares dotted numeric versions (`x.y.z`, a pre-release suffix sorts before the release):
// -1 a < b, 0 equal, 1 a > b. Text without a version compares as 0.0.0.
func CompareVersions(a, b string) int {
	pa, preA := splitVersion(a)
	pb, preB := splitVersion(b)
	for i := range pa {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case preA == preB:
		return 0
	case preA == "":
		return 1
	case preB == "":
		return -1
	case preA < preB:
		return -1
	default:
		return 1
	}
}

func splitVersion(v string) ([3]int, string) {
	var out [3]int
	m := ParseVersion(v)
	core, pre, _ := strings.Cut(m, "-")
	for i, p := range strings.SplitN(core, ".", 3) {
		out[i], _ = strconv.Atoi(p)
	}
	return out, pre
}

type versionKey struct {
	path string
	size int64
	mod  time.Time
}

type versionCall struct {
	done    chan struct{}
	version string
	err     error
}

type versionCache struct {
	mu       sync.Mutex
	done     map[versionKey]string
	inflight map[versionKey]*versionCall
}

func newVersionCache() *versionCache {
	return &versionCache{done: map[versionKey]string{}, inflight: map[versionKey]*versionCall{}}
}

func keyOf(path string) (versionKey, error) {
	st, err := os.Stat(path)
	if err != nil {
		return versionKey{}, err
	}
	if st.IsDir() {
		return versionKey{}, fmt.Errorf("%s is a folder", path)
	}
	return versionKey{path: path, size: st.Size(), mod: st.ModTime()}, nil
}

// cached is the version already known for path (no probe).
func (c *versionCache) cached(path string) (string, bool) {
	k, err := keyOf(path)
	if err != nil {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.done[k]
	return v, ok
}

// get asks probe once per (path, size, mtime); concurrent callers share one probe. The probe runs detached from the
// caller's context (a describe that stops waiting still fills the cache), bounded by its own timeout.
func (c *versionCache) get(ctx context.Context, path string, probe func(context.Context, string) (string, error)) (string, error) {
	k, err := keyOf(path)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	if v, ok := c.done[k]; ok {
		c.mu.Unlock()
		return v, nil
	}
	call := c.inflight[k]
	if call == nil {
		call = &versionCall{done: make(chan struct{})}
		c.inflight[k] = call
		go func() {
			pctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			v, perr := probe(pctx, path)
			cancel()
			c.mu.Lock()
			call.version, call.err = v, perr
			if perr == nil {
				c.done[k] = v
			}
			delete(c.inflight, k)
			c.mu.Unlock()
			close(call.done)
		}()
	}
	c.mu.Unlock()
	select {
	case <-call.done:
		return call.version, call.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// RunVersionCommand runs `<path> <args...>` (silenced like a launch) and returns the first version in its output
// (a variable so adapter tests need no real binary, like acp-pi's piVersionOf).
var RunVersionCommand = runVersionCommand

func runVersionCommand(ctx context.Context, path string, args []string) (string, error) {
	var out, errOut bytes.Buffer
	env := append(os.Environ(), DefaultSilentEnv...)
	mp, err := proc.Start(ctx, proc.Spec{Path: path, Args: slices.Clone(args), Env: env, Stdout: &out, Stderr: &errOut})
	if err != nil {
		return "", fmt.Errorf("run %s %s: %w", path, strings.Join(args, " "), err)
	}
	werr := mp.Wait()
	if v := ParseVersion(out.String()); v != "" {
		return v, nil
	}
	if v := ParseVersion(errOut.String()); v != "" {
		return v, nil
	}
	text := strings.TrimSpace(out.String() + "\n" + errOut.String())
	if len(text) > 300 {
		text = text[:300] + "…"
	}
	if ctx.Err() != nil {
		return "", fmt.Errorf("%s %s did not answer in time", path, strings.Join(args, " "))
	}
	if werr != nil {
		return "", fmt.Errorf("%s %s failed (%v): %s", path, strings.Join(args, " "), werr, text)
	}
	return "", fmt.Errorf("%s %s printed no version: %s", path, strings.Join(args, " "), text)
}

// probeVersion: the spec's own probe (pi), else `<path> --version` (or the spec's VersionArgs).
func (h *Handler) probeVersion(ctx context.Context, path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("no program to ask for its version")
	}
	return h.versions.get(ctx, path, func(pctx context.Context, p string) (string, error) {
		if h.spec.ProbeVersion != nil {
			return h.spec.ProbeVersion(pctx, p)
		}
		args := h.spec.VersionArgs
		if len(args) == 0 {
			args = []string{"--version"}
		}
		return RunVersionCommand(pctx, p, args)
	})
}

// describeVersion is the version for DescribeAdapter: the cached answer, or a first probe waited on for at most
// wait (the probe keeps running and fills the cache for the next describe).
func (h *Handler) describeVersion(path string, wait time.Duration) string {
	if v, ok := h.versions.cached(path); ok {
		return v
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	v, _ := h.probeVersion(ctx, path)
	return v
}

// versioned: the tested range applies to this program (its name is one of Spec.VersionedBins, or none are listed).
func (h *Handler) versioned(path string) bool {
	if len(h.spec.VersionedBins) == 0 {
		return true
	}
	base := strings.ToLower(filepath.Base(path))
	base = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(base, ".exe"), ".cmd"), ".bat")
	return slices.Contains(h.spec.VersionedBins, base)
}

// checkMinVersion refuses a program older than the spec's tested minimum, naming the fix.
func (h *Handler) checkMinVersion(ctx context.Context, path string) error {
	min := strings.TrimSpace(h.spec.MinVersion)
	if min == "" || !h.versioned(path) {
		return nil
	}
	pctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	v, err := h.probeVersion(pctx, path)
	if err != nil {
		return fmt.Errorf("无法确认 %s 的版本（%v）：请在 %s 设置页「全局运行环境」重新安装，或把程序路径指向可用的版本", h.spec.DisplayName, err, h.spec.DisplayName)
	}
	if CompareVersions(v, min) < 0 {
		return fmt.Errorf("%s %s 低于已测试的最低版本 %s：请在 %s 设置页「全局运行环境」更新，或把程序路径指向较新的版本（%s）", h.spec.DisplayName, v, min, h.spec.DisplayName, path)
	}
	return nil
}
