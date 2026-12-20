package adapterkit

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// N10: npm's real registry signature over real metadata (copied from the 2026-12-16 probes) verifies with the built-in
// key, offline; a changed integrity or another package name does not.
func TestRealNpmSignaturesVerifyWithTheBuiltInKey(t *testing.T) {
	const keyid = "SHA256:DhQ8wR5APBvFHLF/+Tc+AYvPOdTpcIDqOhxsBHRwC7U"
	cases := []struct {
		name, version, integrity, sig string
	}{
		{
			"@anthropic-ai/claude-code-win32-x64", "2.1.348",
			"sha512-noGrZBB6olZ9wU5EFlxPm0qTivBCdvYiVfl3xVW6zHsdcSjz83R8w5JB/5kfcyaRCjke+/hg5VBCWO0/UyLkmg==",
			"MEYCIQCUj2Gu5Kxm+tGa2Yd9Z4coHh7zsNTMEd2PckNmIiBiLQIhAJ9in54Rr9SQaCAz5c6vRvowUCAGgUZEh/cE7vRlTz4t",
		},
		{
			"@openai/codex", "0.178.0-win32-x64",
			"sha512-/U9I4O4fMDw6NHxvFhgtWnE0LVnQHIOz/dE8ktVFCH/K6dE/3AeDTa2/02KJ9/Itle7zxIyTjYepypJJmLnzAg==",
			"MEUCIQClkQwPEGjHNPCbk1e0LKhMCexxNffZBFx0WWzeNNTiZQIgJ1ynXK6qHmtS69tJnXvp1qp08xTz4yHwOH07kdBjOH8=",
		},
	}
	ctx := context.Background()
	for _, c := range cases {
		sigs := []npmSignature{{KeyID: keyid, Sig: c.sig}}
		if err := verifyNpmIntegrity(ctx, nil, c.name, c.version, c.integrity, sigs); err != nil {
			t.Fatalf("%s@%s: %v", c.name, c.version, err)
		}
		tampered := strings.Replace(c.integrity, "sha512-", "sha512-A", 1)
		if err := verifyNpmIntegrity(ctx, nil, c.name, c.version, tampered, sigs); err == nil {
			t.Fatalf("%s: a changed integrity verified", c.name)
		}
		if err := verifyNpmIntegrity(ctx, nil, c.name+"-evil", c.version, c.integrity, sigs); err == nil {
			t.Fatalf("%s: another package's name verified", c.name)
		}
	}
}

// fakeNpm is a registry serving one signed version (with a test key) and its dist-tags.
type fakeNpm struct {
	key        *ecdsa.PrivateKey
	keyid      string
	pkg        string
	version    string
	integrity  string
	unsigned   bool
	badSig     bool
	docName    string
	tarballRel bool
}

func newTestNpmKey(t *testing.T, keyid string, register bool) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if register {
		der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
		if err != nil {
			t.Fatal(err)
		}
		npmKeysMu.Lock()
		npmSigningKeys[keyid] = base64.StdEncoding.EncodeToString(der)
		npmKeysMu.Unlock()
		t.Cleanup(func() {
			npmKeysMu.Lock()
			delete(npmSigningKeys, keyid)
			npmKeysMu.Unlock()
		})
	}
	return k
}

func (f *fakeNpm) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/-/package/" + f.pkg + "/dist-tags":
			_, _ = w.Write([]byte(`{"latest":"` + f.version + `","stable":"` + f.version + `"}`))
		case "/" + f.pkg + "/" + f.version:
			name := f.pkg
			if f.docName != "" {
				name = f.docName
			}
			msg := sha256.Sum256([]byte(f.pkg + "@" + f.version + ":" + f.integrity))
			sig, err := ecdsa.SignASN1(rand.Reader, f.key, msg[:])
			if err != nil {
				t.Error(err)
			}
			if f.badSig {
				sig[len(sig)-1] ^= 0xff
			}
			dist := map[string]any{"integrity": f.integrity, "tarball": "https://elsewhere.invalid/x.tgz"}
			if f.tarballRel {
				dist["tarball"] = "/" + f.pkg + "/-/x.tgz"
			}
			if !f.unsigned {
				dist["signatures"] = []map[string]string{{"keyid": f.keyid, "sig": base64.StdEncoding.EncodeToString(sig)}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"name": name, "version": f.version, "dist": dist})
		default:
			http.NotFound(w, r)
		}
	})
}

func testIntegrity() (string, string) {
	raw := make([]byte, 64)
	for i := range raw {
		raw[i] = byte(i + 1)
	}
	return "sha512-" + base64.StdEncoding.EncodeToString(raw), "sha512:" + hex.EncodeToString(raw)
}

// N2 / N3 / N6: the version, metadata and tarball come from the chosen registry; the sha512 is used only with a valid
// npm signature over this package and version; a mirror's own tarball address is not read.
func TestNpmDistIsReadFromTheChosenRegistryAndMustBeSigned(t *testing.T) {
	integrity, want := testIntegrity()
	key := newTestNpmKey(t, "SHA256:l54-test", true)
	f := &fakeNpm{key: key, keyid: "SHA256:l54-test", pkg: "@s/p-win32-x64", version: "2.0.0", integrity: integrity, tarballRel: true}
	// Like Tencent's and Huawei's, this registry lives under a path (/npm).
	mux := http.NewServeMux()
	mux.Handle("/npm/", http.StripPrefix("/npm", f.handler(t)))
	srv2 := httptest.NewServer(mux)
	defer srv2.Close()
	reg := NpmRegistry{SourceID: SourceNpmTencent, Name: "npm 镜像（腾讯云）", Base: srv2.URL + "/npm"}
	ctx := context.Background()

	v, err := FetchNpmDistTag(ctx, srv2.Client(), reg, "@s/p-win32-x64", "stable")
	if err != nil || v != "2.0.0" {
		t.Fatalf("dist-tag: %q %v", v, err)
	}
	dist, err := FetchNpmDist(ctx, srv2.Client(), reg, "@s/p-win32-x64", "2.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if dist.SHA512 != want || dist.TarballURL != srv2.URL+"/npm/@s/p-win32-x64/-/p-win32-x64-2.0.0.tgz" {
		t.Fatalf("dist: %+v", dist)
	}
	if _, err := FetchNpmDist(ctx, srv2.Client(), reg, "@s/p-win32-x64", "9.9.9"); err == nil || !strings.Contains(err.Error(), "腾讯云") {
		t.Fatalf("a missing version must name the registry: %v", err)
	}

	f.unsigned = true
	if _, err := FetchNpmDist(ctx, srv2.Client(), reg, "@s/p-win32-x64", "2.0.0"); err == nil || !strings.Contains(err.Error(), "没有 npm 官方签名") {
		t.Fatalf("unsigned metadata accepted: %v", err)
	}
	f.unsigned, f.badSig = false, true
	if _, err := FetchNpmDist(ctx, srv2.Client(), reg, "@s/p-win32-x64", "2.0.0"); err == nil || !strings.Contains(err.Error(), "验不过") {
		t.Fatalf("a bad signature accepted: %v", err)
	}
	f.badSig, f.docName = false, "@s/other"
	if _, err := FetchNpmDist(ctx, srv2.Client(), reg, "@s/p-win32-x64", "2.0.0"); err == nil {
		t.Fatal("metadata of another package accepted")
	}
}

// N4 / N5: a key that is built in needs no npmjs.org; an unknown key is read from npm's key list, and when that cannot
// be reached the error says so — nothing is trusted unverified.
func TestUnknownNpmKeyIsReadFromNpmOrRefused(t *testing.T) {
	integrity, _ := testIntegrity()
	key := newTestNpmKey(t, "SHA256:l54-rotated", false)
	f := &fakeNpm{key: key, keyid: "SHA256:l54-rotated", pkg: "@s/q", version: "1.0.0", integrity: integrity}
	reg := httptest.NewServer(f.handler(t))
	defer reg.Close()
	r := NpmRegistry{SourceID: SourceNpmMirror, Name: "npm 镜像（npmmirror）", Base: reg.URL}
	ctx := context.Background()

	oldKeys := NpmOfficialKeysURL
	defer func() { NpmOfficialKeysURL = oldKeys }()
	NpmOfficialKeysURL = "http://127.0.0.1:1/-/npm/v1/keys" // unreachable
	if _, err := FetchNpmDist(ctx, reg.Client(), r, "@s/q", "1.0.0"); err == nil || !strings.Contains(err.Error(), "连不上 registry.npmjs.org") {
		t.Fatalf("unknown key without npmjs.org: %v", err)
	}

	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	keys := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{"keyid": "SHA256:l54-rotated", "key": base64.StdEncoding.EncodeToString(der)}}})
	}))
	defer keys.Close()
	NpmOfficialKeysURL = keys.URL + "/-/npm/v1/keys"
	t.Cleanup(func() {
		npmKeysMu.Lock()
		delete(npmSigningKeys, "SHA256:l54-rotated")
		npmKeysMu.Unlock()
	})
	if _, err := FetchNpmDist(ctx, reg.Client(), r, "@s/q", "1.0.0"); err != nil {
		t.Fatalf("a key read from npm's list: %v", err)
	}
}

// N1 / N9: every npm registry is a source with the same channels; "npm-mirror" stays npmmirror.
func TestNpmInstallSources(t *testing.T) {
	srcs := NpmInstallSources([]string{"stable", "latest"}, "stable")
	if len(srcs) != len(NpmRegistries) || srcs[0].ID != SourceNpmMirror || srcs[0].DefaultChannel != "stable" || !srcs[0].SupportsVersionPin {
		t.Fatalf("sources: %+v", srcs)
	}
	reg, ok := NpmRegistryOf(SourceNpmMirror)
	if !ok || reg.Base != "https://registry.npmmirror.com" {
		t.Fatalf("npm-mirror: %+v", reg)
	}
	for _, id := range []string{SourceNpmTencent, SourceNpmHuawei, SourceNpmOfficial} {
		if !IsNpmSource(id) {
			t.Fatalf("%s is not an npm source", id)
		}
	}
	if IsNpmSource(SourceGitHub) {
		t.Fatal("github is not an npm source")
	}
}
