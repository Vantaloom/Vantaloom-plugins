package node_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	commonv1 "vantaloom.dev/proto/gen/vantaloom/common/v1"
	"vantaloom.dev/sdk/go/node"
	"vantaloom.dev/sdk/go/proc"
	"vantaloom.dev/sdk/go/transport"
)

func TestLoadOrInitNodeIDAdoptsExistingLoomnetConfig(t *testing.T) {
	dir := t.TempDir()
	cfgDir := filepath.Join(dir, "config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "loomnet.json"), []byte(`{"nodeId":"node-aabbccddeeff"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := node.LoadOrInitNodeID(dir)
	if err != nil {
		t.Fatalf("LoadOrInitNodeID failed: %v", err)
	}
	if got != "node-aabbccddeeff" {
		t.Fatalf("expected adopted node-aabbccddeeff, got %q", got)
	}
	// Second read loads from node_identity.json deterministically.
	got2, err := node.LoadOrInitNodeID(dir)
	if err != nil || got2 != got {
		t.Fatalf("expected deterministic %q, got %q (err=%v)", got, got2, err)
	}
}

func TestRouterRecognizesCanonicalSelfIDWithoutLoop(t *testing.T) {
	var localHits int
	router := node.NewRouter("node-self12345678", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		localHits++
		w.WriteHeader(http.StatusOK)
	}))

	for _, target := range []string{"", "local", "node-self12345678"} {
		req := httptest.NewRequest(http.MethodPost, "/test", nil)
		if target != "" {
			req.Header.Set(node.HeaderTargetNode, target)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("target %q expected 200 local hit, got %d", target, rec.Code)
		}
	}
	if localHits != 3 {
		t.Fatalf("expected 3 local hits, got %d", localHits)
	}
}

func TestCapabilityHTTPClientPropagatesContextTargetNode(t *testing.T) {
	var gotNode, gotCap string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotNode = r.Header.Get(node.HeaderTargetNode)
		gotCap = r.Header.Get(transport.CapabilityHeader)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cli := transport.CapabilityHTTPClient(srv.Client(), "conversations", "tok-1", "core.orchestration")
	ctx := node.WithTargetNode(context.Background(), "node-remote99")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/rpc", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if gotNode != "node-remote99" {
		t.Fatalf("expected X-Vantaloom-Node-Id=node-remote99, got %q", gotNode)
	}
	if gotCap != "conversations" {
		t.Fatalf("expected capability=conversations, got %q", gotCap)
	}
}

func TestWorkspaceURIPartitionPreservesCrossOSSeparators(t *testing.T) {
	roots := []string{
		"machine://node-linux1/home/ubuntu/trainer",
		"machine://node-win2/D:/Projects/Engine",
		"machine://node-self/Users/me/local-proj",
	}
	explicit := []*commonv1.MachinePath{
		{NodeId: "node-linux1", Path: "/mnt/datasets", Label: "datasets", ReadOnly: true},
	}
	localRoots, remoteMounts, remoteNodes := node.PartitionWorkspaces(roots, explicit, "node-self")
	if len(localRoots) != 1 {
		t.Fatalf("expected 1 local root, got %v", localRoots)
	}
	if len(remoteMounts) != 3 {
		t.Fatalf("expected 3 remote mounts, got %v", remoteMounts)
	}
	// Crucial cross-OS invariant: POSIX forward slashes MUST NOT be mangled to backslashes on Windows!
	if remoteMounts[0].NodeId != "node-linux1" || remoteMounts[0].Path != "/home/ubuntu/trainer" {
		t.Fatalf("POSIX path mangled: %+v", remoteMounts[0])
	}
	if remoteMounts[1].NodeId != "node-win2" || remoteMounts[1].Path != "D:/Projects/Engine" {
		t.Fatalf("Windows drive path unexpected: %+v", remoteMounts[1])
	}
	if !remoteMounts[2].ReadOnly || remoteMounts[2].Label != "datasets" {
		t.Fatalf("explicit readOnly mount metadata lost: %+v", remoteMounts[2])
	}
	if len(remoteNodes) != 2 || remoteNodes[0] != "node-linux1" || remoteNodes[1] != "node-win2" {
		t.Fatalf("unexpected remoteNodes: %v", remoteNodes)
	}
}

func TestPrependPathEnvCaseInsensitiveWindowsPath(t *testing.T) {
	in := []string{"SystemRoot=C:\\Windows", "Path=C:\\Windows\\System32"}
	out := proc.PrependPathEnv(in, "C:\\vtl-bin")
	if len(out) != 2 {
		t.Fatalf("expected 2 entries without duplicate PATH, got %v", out)
	}
	if out[1][:5] != "Path=" {
		t.Fatalf("expected original casing Path= preserved, got %q", out[1])
	}
}

func TestValidatePortableRelPathAndStrictDescendant(t *testing.T) {
	valid := []string{
		"a.txt",
		".gitignore",
		"sub/.env.example",
		"deep/dir/con_fig.json",
		"assets/aux_helper.png",
	}
	for _, rel := range valid {
		if err := node.ValidatePortableRelPath(rel); err != nil {
			t.Fatalf("expected valid rel %q, got error: %v", rel, err)
		}
		winChild := node.JoinPathAnyOS(`D:\workspace\target`, rel)
		if !node.IsStrictDescendantPathAnyOS(`D:\workspace\target`, winChild) {
			t.Fatalf("expected %q inside Windows base, got %q", rel, winChild)
		}
		posixChild := node.JoinPathAnyOS("/srv/workspace/target", rel)
		if !node.IsStrictDescendantPathAnyOS("/srv/workspace/target", posixChild) {
			t.Fatalf("expected %q inside POSIX base, got %q", rel, posixChild)
		}
	}

	invalid := []string{
		"",
		"/etc/passwd",
		`\Windows\System32`,
		"trailing/",
		"a//b",
		".",
		"..",
		"a/../b",
		`foo\..\..\evil.dll`,
		`sub\nested.txt`,
		"C:drive_rel.txt",
		"file.txt:ads_stream",
		"10:00.log",
		"bad\x00null.txt",
		"bad\nline.txt",
		"CON",
		"con.txt",
		"sub/NUL.tar.gz",
		"PRN",
		"aux.c",
		"COM1",
		"com9.log",
		"LPT1.out",
	}
	for _, rel := range invalid {
		if err := node.ValidatePortableRelPath(rel); err == nil {
			t.Fatalf("SECURITY: expected ValidatePortableRelPath(%q) to fail, but it succeeded!", rel)
		}
	}

	if node.IsStrictDescendantPathAnyOS(`D:\workspace\target`, `D:\workspace\target`) {
		t.Fatal("base itself must not count as strict descendant")
	}
	if node.IsStrictDescendantPathAnyOS(`D:\workspace\target`, `D:\workspace\target2\file.txt`) {
		t.Fatal("sibling prefix directory must not match strict descendant")
	}
	escapedWin := node.JoinPathAnyOS(`D:\workspace\target`, `foo\..\..\evil.txt`)
	if node.IsStrictDescendantPathAnyOS(`D:\workspace\target`, escapedWin) {
		t.Fatalf("escaped Windows path %q must not be strict descendant", escapedWin)
	}
}
