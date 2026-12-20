package adapterkit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect"

	acphostv1 "vantaloom.dev/proto/gen/vantaloom/plugins/acp_host/v1"
)

func TestParseAndCompareVersions(t *testing.T) {
	if v := ParseVersion("codex-cli 0.174.0"); v != "0.174.0" {
		t.Fatalf("codex: %q", v)
	}
	if v := ParseVersion("2.1.348 (Claude Code)"); v != "2.1.348" {
		t.Fatalf("claude: %q", v)
	}
	if v := ParseVersion("pi 1.10.0-beta.2\n"); v != "1.10.0-beta.2" {
		t.Fatalf("pre-release: %q", v)
	}
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"0.174.0", "0.178.0", -1},
		{"2.1.348", "2.1.337", 1},
		{"1.10.0", "1.9.9", 1},
		{"1.10.0-beta", "1.10.0", -1},
		{"1.10.0", "1.10.0", 0},
		{"v1.5.32", "1.5.0", 1},
	} {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Fatalf("CompareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestResolveQueryChecksTheChosenSource(t *testing.T) {
	sources := []InstallSource{
		{ID: SourceOfficial, Channels: []string{"stable", "latest"}, DefaultChannel: "stable", SupportsVersionPin: true},
		{ID: SourceGitHubMirror, NeedsMirrorPrefix: true, SupportsVersionPin: true},
		{ID: "latest-only"},
	}
	q, err := resolveQuery(sources, DownloadQuery{})
	if err != nil || q.Source != SourceOfficial || q.Channel != "stable" {
		t.Fatalf("default: %+v %v", q, err)
	}
	if _, err := resolveQuery(sources, DownloadQuery{Source: "npm-mirror"}); err == nil {
		t.Fatal("a source the agent does not declare must be refused, not swapped")
	}
	if _, err := resolveQuery(sources, DownloadQuery{Channel: "nightly"}); err == nil {
		t.Fatal("unknown channel accepted")
	}
	if _, err := resolveQuery(sources, DownloadQuery{Source: SourceGitHubMirror}); err == nil {
		t.Fatal("github mirror without a prefix accepted")
	}
	if _, err := resolveQuery(sources, DownloadQuery{Source: SourceGitHubMirror, MirrorPrefix: "http://insecure.example/"}); err == nil {
		t.Fatal("non-https mirror prefix accepted")
	}
	if _, err := resolveQuery(sources, DownloadQuery{Source: "latest-only", Version: "1.0.0"}); err == nil {
		t.Fatal("a version pin on a latest-only source accepted")
	}
	if _, err := resolveQuery(sources, DownloadQuery{Version: "1.x"}); err == nil {
		t.Fatal("malformed version accepted")
	}
	q, err = resolveQuery(sources, DownloadQuery{Version: "v2.1.300", Channel: "latest"})
	if err != nil || q.Version != "2.1.300" || q.Channel != "latest" {
		t.Fatalf("pin: %+v %v", q, err)
	}
}

func TestGitHubLookupUsesRedirectAndExpandedAssetsOrSidecarChecksum(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	sideSum := strings.Repeat("cd", 32)
	var apiHit atomic.Bool
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/repos/") {
			apiHit.Store(true)
			http.Error(w, "api.github.com must not be called", http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/o/r/releases/latest":
			http.Redirect(w, r, srv.URL+"/o/r/releases/tag/v1.2.3", http.StatusFound)
		case "/o/r/releases/expanded_assets/v1.2.3":
			_, _ = w.Write([]byte(`<ul>
<li class="Box-row"><a href="/o/r/releases/download/v1.2.3/a.tar.gz">a.tar.gz</a><span>sha256:` + sum + `</span></li>
<li class="Box-row"><a href="/o/r/releases/download/v1.2.3/sidecar.tar.gz">sidecar.tar.gz</a></li>
<li class="Box-row"><a href="/o/r/releases/download/v1.2.3/sidecar.tar.gz.sha256">sidecar.tar.gz.sha256</a></li>
<li class="Box-row"><a href="/o/r/releases/download/v1.2.3/nodigest.zip">nodigest.zip</a></li>
</ul>`))
		case "/o/r/releases/download/v1.2.3/sidecar.tar.gz.sha256":
			_, _ = w.Write([]byte(sideSum + "  sidecar.tar.gz\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	oldGH := GitHubWebBase
	GitHubWebBase = srv.URL
	defer func() { GitHubWebBase = oldGH }()
	ctx := context.Background()

	rel, err := FetchGitHubRelease(ctx, srv.Client(), "o/r", "")
	if err != nil {
		t.Fatal(err)
	}
	if apiHit.Load() {
		t.Fatal("FetchGitHubRelease must not hit /repos/ on api.github.com")
	}
	if rel.TagName != "v1.2.3" {
		t.Fatalf("tag = %q, want v1.2.3", rel.TagName)
	}
	u, got, err := rel.Asset("a.tar.gz")
	if err != nil || got != sum || u != srv.URL+"/o/r/releases/download/v1.2.3/a.tar.gz" {
		t.Fatalf("inline digest asset: %q %q %v", u, got, err)
	}
	uSide, gotSide, err := rel.Asset("sidecar.tar.gz")
	if err != nil || gotSide != sideSum || !strings.HasSuffix(uSide, "/sidecar.tar.gz") {
		t.Fatalf("sidecar checksum asset: %q %q %v", uSide, gotSide, err)
	}
	if _, _, err := rel.Asset("nodigest.zip"); err == nil {
		t.Fatal("an asset without a digest must be refused")
	}
	if _, err := FetchGitHubRelease(ctx, srv.Client(), "o/r", "v9.9.9"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing tag: %v", err)
	}
	mirrored, err := ApplyMirrorPrefix("https://gh.example/", u)
	if err != nil || mirrored != "https://gh.example/"+u {
		t.Fatalf("mirror: %q %v", mirrored, err)
	}

	rateLimited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "1800000000")
		http.Error(w, "API rate limit exceeded", http.StatusForbidden)
	}))
	defer rateLimited.Close()
	GitHubWebBase = rateLimited.URL
	if _, err := FetchGitHubRelease(ctx, rateLimited.Client(), "o/r", ""); err == nil || !strings.Contains(err.Error(), "限流") || !strings.Contains(err.Error(), "重置") {
		t.Fatalf("expected clear rate-limit reset reason, got: %v", err)
	}
}

func TestPackageManagerBinDirsPerOS(t *testing.T) {
	env := map[string]string{"APPDATA": `C:\Users\u\AppData\Roaming`, "LOCALAPPDATA": `C:\Users\u\AppData\Local`, "NVM_SYMLINK": `C:\nvm4w\nodejs`}
	win := PackageManagerBinDirs(ToolEnv{
		GOOS: "windows", Home: `C:\Users\u`, Getenv: func(k string) string { return env[k] },
		ReadFile: func(p string) ([]byte, error) {
			if p == `C:\Users\u\.npmrc` {
				return []byte("registry=https://r\nprefix=D:\\Develop\\NodeJS\\npm-global\n"), nil
			}
			return nil, os.ErrNotExist
		},
	})
	want := map[string]string{
		`D:\Develop\NodeJS\npm-global`:                    OriginNpm,
		`C:\Users\u\AppData\Roaming\npm`:                  OriginNpm,
		`C:\Users\u\AppData\Local\pnpm`:                   OriginPnpm,
		`C:\Users\u\.bun\bin`:                             OriginBun,
		`C:\Users\u\AppData\Local\Volta\bin`:              OriginVolta,
		`C:\nvm4w\nodejs`:                                 OriginNvm,
		`C:\Users\u\scoop\shims`:                          OriginScoop,
		`C:\Users\u\AppData\Local\Microsoft\WinGet\Links`: OriginWinget,
	}
	got := map[string]string{}
	for _, d := range win {
		got[d.Path] = d.Origin
	}
	for p, o := range want {
		if got[p] != o {
			t.Fatalf("windows: %s want %s, got %q (all %v)", p, o, got[p], win)
		}
	}
	if win[0].Path != `D:\Develop\NodeJS\npm-global` {
		t.Fatalf("a custom npm prefix comes first: %v", win)
	}

	if runtime.GOOS == "windows" {
		return // the Unix paths below are joined with filepath on this machine
	}
	mac := PackageManagerBinDirs(ToolEnv{GOOS: "darwin", Home: "/Users/u", Getenv: func(string) string { return "" },
		Glob: func(string) ([]string, error) {
			return []string{"/Users/u/.nvm/versions/node/v18.20.0/bin", "/Users/u/.nvm/versions/node/v22.3.0/bin"}, nil
		}})
	gotMac := map[string]string{}
	for _, d := range mac {
		gotMac[d.Path] = d.Origin
	}
	for p, o := range map[string]string{"/opt/homebrew/bin": OriginHomebrew, "/usr/local/bin": OriginHomebrew, "/Users/u/.nvm/versions/node/v22.3.0/bin": OriginNvm, "/Users/u/Library/pnpm": OriginPnpm} {
		if gotMac[p] != o {
			t.Fatalf("darwin: %s want %s (all %v)", p, o, mac)
		}
	}
}

func TestNpmrcPrefixExpands(t *testing.T) {
	get := func(k string) string { return map[string]string{"HOME": "/h"}[k] }
	if p := npmrcPrefix("# c\nprefix = ~/.npm-global\n", "/h", get); p != "/h/.npm-global" {
		t.Fatalf("tilde: %q", p)
	}
	if p := npmrcPrefix("prefix=${HOME}/npm\n", "/h", get); p != "/h/npm" {
		t.Fatalf("env: %q", p)
	}
	if p := npmrcPrefix("registry=x\n", "/h", get); p != "" {
		t.Fatalf("absent: %q", p)
	}
}

func writeProgram(t *testing.T, dir, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// D1: Vantaloom's own install wins over a program of the same name on PATH.
func TestManagedInstallIsPreferredOverPath(t *testing.T) {
	onPath := t.TempDir()
	writeProgram(t, onPath, "l42agent")
	managed := writeProgram(t, filepath.Join(t.TempDir(), "acp-bins", "l42"), "l42agent")
	t.Setenv("PATH", onPath)
	old := RunVersionCommand
	RunVersionCommand = func(context.Context, string, []string) (string, error) { return "1.0.0", nil }
	defer func() { RunVersionCommand = old }()

	h := NewHandler(Spec{RuntimeID: "l42", CandidateBins: []string{"l42agent"}})
	res, err := h.DescribeAdapter(context.Background(), connect.NewRequest(&acphostv1.DescribeAdapterRequest{ExtraBinDirs: []string{filepath.Dir(managed)}}))
	if err != nil {
		t.Fatal(err)
	}
	rt := res.Msg.GetRuntime()
	if rt.GetResolvedPath() != managed || rt.GetBinaryOrigin() != OriginManaged || rt.GetInstalledVersion() != "1.0.0" {
		t.Fatalf("managed must win: %q origin %q version %q", rt.GetResolvedPath(), rt.GetBinaryOrigin(), rt.GetInstalledVersion())
	}
	res, err = h.DescribeAdapter(context.Background(), connect.NewRequest(&acphostv1.DescribeAdapterRequest{}))
	if err != nil || res.Msg.GetRuntime().GetBinaryOrigin() != OriginPath {
		t.Fatalf("without a managed copy PATH is used: %q %v", res.Msg.GetRuntime().GetBinaryOrigin(), err)
	}
}

// V4: a launch refuses a program older than the tested minimum and names the fix; the version is asked once.
func TestLaunchRefusesAProgramOlderThanTheMinimum(t *testing.T) {
	prog := writeProgram(t, t.TempDir(), "l42old")
	var calls atomic.Int32
	version := "0.9.0"
	old := RunVersionCommand
	RunVersionCommand = func(_ context.Context, path string, args []string) (string, error) {
		calls.Add(1)
		if path != prog || len(args) != 1 || args[0] != "--version" {
			t.Errorf("probe %s %v", path, args)
		}
		return version, nil
	}
	defer func() { RunVersionCommand = old }()

	h := NewHandler(Spec{RuntimeID: "l42", DisplayName: "L42", MinVersion: "1.0.0", CandidateBins: []string{"l42old"}})
	req := &acphostv1.PrepareLaunchRequest{RuntimeDataDir: t.TempDir(), UserOverride: &acphostv1.RuntimeOverrideConfig{ExecutablePath: prog}}
	_, err := h.PrepareLaunch(context.Background(), connect.NewRequest(req))
	if err == nil || !strings.Contains(err.Error(), "低于已测试的最低版本 1.0.0") || !strings.Contains(err.Error(), "设置页") {
		t.Fatalf("old program: %v", err)
	}
	if _, err := h.PrepareLaunch(context.Background(), connect.NewRequest(req)); err == nil {
		t.Fatal("second launch of the same old program passed")
	}
	if calls.Load() != 1 {
		t.Fatalf("version asked %d times for one unchanged program", calls.Load())
	}

	h2 := NewHandler(Spec{RuntimeID: "l42", DisplayName: "L42", MinVersion: "1.0.0", CandidateBins: []string{"l42old"}})
	version = "1.0.1"
	if _, err := h2.PrepareLaunch(context.Background(), connect.NewRequest(req)); err != nil {
		t.Fatalf("new enough program refused: %v", err)
	}
}

func TestLaunchRefusesAProgramWhoseVersionCannotBeRead(t *testing.T) {
	prog := writeProgram(t, t.TempDir(), "l42broken")
	old := RunVersionCommand
	RunVersionCommand = func(context.Context, string, []string) (string, error) { return "", errors.New("exit status 1") }
	defer func() { RunVersionCommand = old }()
	h := NewHandler(Spec{RuntimeID: "l42", DisplayName: "L42", MinVersion: "1.0.0"})
	_, err := h.PrepareLaunch(context.Background(), connect.NewRequest(&acphostv1.PrepareLaunchRequest{
		RuntimeDataDir: t.TempDir(), UserOverride: &acphostv1.RuntimeOverrideConfig{ExecutablePath: prog},
	}))
	if err == nil || !strings.Contains(err.Error(), "无法确认") {
		t.Fatalf("unreadable version: %v", err)
	}
}

func TestResolveDownloadRequiresAnOfficialChecksum(t *testing.T) {
	h := NewHandler(Spec{
		RuntimeID: "l42", DisplayName: "L42",
		InstallSources: []InstallSource{{ID: SourceOfficial}},
		ResolveDownload: func(context.Context, ResolvedQuery, *http.Client) (*acphostv1.AcpAdapterServiceResolveDownloadResponse, error) {
			return &acphostv1.AcpAdapterServiceResolveDownloadResponse{DownloadUrl: "https://x/a.zip"}, nil
		},
	})
	_, err := h.ResolveDownload(context.Background(), connect.NewRequest(&acphostv1.AcpAdapterServiceResolveDownloadRequest{Goos: "linux", Goarch: "amd64"}))
	if err == nil || !strings.Contains(err.Error(), "校验值") {
		t.Fatalf("unchecked package accepted: %v", err)
	}
}

// V4: the tested range is the vendor CLI's — a third-party ACP wrapper found under another candidate name
// (claude-agent-acp, codex-acp…) has its own version numbers and is neither gated nor shown against the range.
func TestVersionGateAppliesToTheVendorProgramOnly(t *testing.T) {
	wrapper := writeProgram(t, t.TempDir(), "l42-agent-acp")
	old := RunVersionCommand
	RunVersionCommand = func(context.Context, string, []string) (string, error) { return "0.3.0", nil }
	defer func() { RunVersionCommand = old }()
	h := NewHandler(Spec{RuntimeID: "l42", DisplayName: "L42", MinVersion: "2.0.0", MaxTestedVersion: "2.1.0", VersionedBins: []string{"l42"}})
	ov := &acphostv1.RuntimeOverrideConfig{ExecutablePath: wrapper}
	if _, err := h.PrepareLaunch(context.Background(), connect.NewRequest(&acphostv1.PrepareLaunchRequest{RuntimeDataDir: t.TempDir(), UserOverride: ov})); err != nil {
		t.Fatalf("a wrapper must not be gated by the CLI's range: %v", err)
	}
	res, err := h.DescribeAdapter(context.Background(), connect.NewRequest(&acphostv1.DescribeAdapterRequest{UserOverride: ov}))
	if err != nil || res.Msg.GetRuntime().GetMinVersion() != "" || res.Msg.GetRuntime().GetInstalledVersion() != "" {
		t.Fatalf("a wrapper is shown against the CLI's range: %+v %v", res.Msg.GetRuntime(), err)
	}
	vres, err := h.ProbeBinaryVersion(context.Background(), connect.NewRequest(&acphostv1.AcpAdapterServiceProbeBinaryVersionRequest{ExecutablePath: wrapper}))
	if err != nil || vres.Msg.GetVersion() != "0.3.0" || vres.Msg.GetMinVersion() != "" {
		t.Fatalf("probe of a wrapper: %+v %v", vres, err)
	}
}
