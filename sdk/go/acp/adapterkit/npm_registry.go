package adapterkit

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// L42 / L54 ④: agents published through npm (Claude Code's and Codex's native platform packages) can be installed from
// the official registry or a domestic mirror. Whichever registry answers, the package's sha512 integrity is trusted only
// when it carries the npm registry's own signature (ECDSA P-256 over "<name>@<version>:<integrity>"), checked with npm's
// public keys — so a mirror can serve the bytes and even the metadata, but cannot change what is installed, and
// registry.npmjs.org need not be reachable. Every request goes through the http client the host built from the proxy.

// NpmRegistry is one npm registry a download source reads from.
type NpmRegistry struct {
	SourceID string
	// Name is how errors name it ("npm 镜像（腾讯云）").
	Name string
	Base string
}

// NpmRegistries are the npm sources, in the order the advanced settings list them (variables so tests point them at
// fake servers). Checked 2026-12-16: all serve the agents' platform packages with npm's signed integrity (L42 spec §5.1).
var NpmRegistries = []NpmRegistry{
	{SourceID: SourceNpmMirror, Name: "npm 镜像（npmmirror）", Base: "https://registry.npmmirror.com"},
	{SourceID: SourceNpmTencent, Name: "npm 镜像（腾讯云）", Base: "https://mirrors.cloud.tencent.com/npm"},
	{SourceID: SourceNpmHuawei, Name: "npm 镜像（华为云）", Base: "https://repo.huaweicloud.com/repository/npm"},
	{SourceID: SourceNpmOfficial, Name: "npm 官方源", Base: "https://registry.npmjs.org"},
}

// NpmOfficialKeysURL is where npm publishes its registry signing keys (read only when a signature names a key that is
// not built in).
var NpmOfficialKeysURL = "https://registry.npmjs.org/-/npm/v1/keys"

// NpmRegistryOf is the registry behind an npm download source.
func NpmRegistryOf(sourceID string) (NpmRegistry, bool) {
	for _, r := range NpmRegistries {
		if r.SourceID == sourceID {
			return r, true
		}
	}
	return NpmRegistry{}, false
}

// IsNpmSource: the source id is one of the npm registries.
func IsNpmSource(sourceID string) bool {
	_, ok := NpmRegistryOf(sourceID)
	return ok
}

// NpmInstallSources are the npm sources of an agent, each with the same channels (npm dist-tags) and version pinning.
func NpmInstallSources(channels []string, defaultChannel string) []InstallSource {
	out := make([]InstallSource, 0, len(NpmRegistries))
	for _, r := range NpmRegistries {
		out = append(out, InstallSource{ID: r.SourceID, Channels: channels, DefaultChannel: defaultChannel, SupportsVersionPin: true})
	}
	return out
}

// npmSigningKeys: npm's registry signing keys by keyid (https://registry.npmjs.org/-/npm/v1/keys, read 2026-12-16).
// SHA256:jl3b… expired 2025-01-29 but still verifies what was signed before then. A variable so tests add their own.
var npmSigningKeys = map[string]string{
	"SHA256:DhQ8wR5APBvFHLF/+Tc+AYvPOdTpcIDqOhxsBHRwC7U": "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEY6Ya7W++7aUPzvMTrezH6Ycx3c+HOKYCcNGybJZSCJq/fd7Qa8uuAKtdIkUQtQiEKERhAmE5lMMJhP8OkDOa2g==",
	"SHA256:jl3bwswu80PjjokCgh0o2w5c2U4LhQAE57gj9cz1kzA": "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE1Olb3zMAFFxXKHiIkQO5cJ3Yhl5i6UPp+IhuteBJbuHcA5UogKo0EWtlWwW6KSaKoTNEYL7JlCQiVnkhBktUgg==",
}

var npmKeysMu sync.Mutex

func parseNpmKey(b64 string) (*ecdsa.PublicKey, error) {
	der, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	ec, ok := pub.(*ecdsa.PublicKey)
	if !ok {
		return nil, errors.New("not an ECDSA key")
	}
	return ec, nil
}

// npmKey is the public key for keyid: built in, else read from registry.npmjs.org (npm rotated its key).
func npmKey(ctx context.Context, client *http.Client, keyid string) (*ecdsa.PublicKey, error) {
	npmKeysMu.Lock()
	b64, ok := npmSigningKeys[keyid]
	npmKeysMu.Unlock()
	if !ok {
		body, err := GetMetadata(ctx, client, NpmOfficialKeysURL, "application/json")
		if err != nil {
			return nil, fmt.Errorf("npm 换了签名密钥 %s，连不上 registry.npmjs.org 取新公钥：%w", keyid, err)
		}
		var doc struct {
			Keys []struct {
				KeyID string `json:"keyid"`
				Key   string `json:"key"`
			} `json:"keys"`
		}
		if err := json.Unmarshal(body, &doc); err != nil {
			return nil, fmt.Errorf("读不懂 npm 的公钥列表：%w", err)
		}
		npmKeysMu.Lock()
		for _, k := range doc.Keys {
			if k.KeyID != "" && k.Key != "" {
				npmSigningKeys[k.KeyID] = k.Key
			}
		}
		b64, ok = npmSigningKeys[keyid]
		npmKeysMu.Unlock()
		if !ok {
			return nil, fmt.Errorf("npm 的公钥列表里没有签名密钥 %s", keyid)
		}
	}
	return parseNpmKey(b64)
}

type npmSignature struct {
	KeyID string `json:"keyid"`
	Sig   string `json:"sig"`
}

// verifyNpmIntegrity checks that the npm registry signed "<name>@<version>:<integrity>" (any one valid signature).
func verifyNpmIntegrity(ctx context.Context, client *http.Client, name, version, integrity string, sigs []npmSignature) error {
	if len(sigs) == 0 {
		return errors.New("没有 npm 官方签名")
	}
	digest := sha256.Sum256([]byte(name + "@" + version + ":" + integrity))
	var lastErr error
	for _, s := range sigs {
		pub, err := npmKey(ctx, client, s.KeyID)
		if err != nil {
			lastErr = err
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(s.Sig)
		if err != nil {
			lastErr = fmt.Errorf("签名不是 base64：%w", err)
			continue
		}
		if ecdsa.VerifyASN1(pub, digest[:], raw) {
			return nil
		}
		lastErr = fmt.Errorf("签名（密钥 %s）验不过", s.KeyID)
	}
	return lastErr
}

// NpmDist is a published npm version's tarball on the chosen registry and its signed SHA-512.
type NpmDist struct {
	Version    string
	TarballURL string
	// SHA512 is `sha512:<hex>` (the downloads plugin's digest form).
	SHA512 string
}

// FetchNpmDistTag reads a dist-tag (latest / stable / …) of pkg from the registry. Dist-tags are not signed: a registry
// can only point at another signed version (the deploy's minimum-version check still applies).
func FetchNpmDistTag(ctx context.Context, client *http.Client, reg NpmRegistry, pkg, tag string) (string, error) {
	body, err := GetMetadata(ctx, client, reg.Base+"/-/package/"+pkg+"/dist-tags", "application/json")
	if err != nil {
		return "", fmt.Errorf("%s：读 %s 的版本标签失败：%w", reg.Name, pkg, err)
	}
	var tags map[string]any
	if err := json.Unmarshal(body, &tags); err != nil {
		return "", fmt.Errorf("%s：读不懂 %s 的版本标签：%w", reg.Name, pkg, err)
	}
	v, _ := tags[tag].(string)
	if strings.TrimSpace(v) == "" {
		return "", fmt.Errorf("%s：%s 没有 %q 标签", reg.Name, pkg, tag)
	}
	return strings.TrimSpace(v), nil
}

// FetchNpmDist reads one version of pkg from the registry, checks npm's signature over its sha512 integrity, and
// names the tarball on the same registry (`<base>/<pkg>/-/<unscoped name>-<version>.tgz`; some mirrors give a relative
// `dist.tarball`, so it is not read).
func FetchNpmDist(ctx context.Context, client *http.Client, reg NpmRegistry, pkg, version string) (*NpmDist, error) {
	body, err := GetMetadata(ctx, client, reg.Base+"/"+pkg+"/"+url.PathEscape(version), "application/json")
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("%s 没有 %s %s：%w", reg.Name, pkg, version, err)
		}
		return nil, fmt.Errorf("%s：读 %s@%s 失败：%w", reg.Name, pkg, version, err)
	}
	var doc struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		Dist    struct {
			Integrity  string         `json:"integrity"`
			Signatures []npmSignature `json:"signatures"`
		} `json:"dist"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("%s：读不懂 %s@%s：%w", reg.Name, pkg, version, err)
	}
	if doc.Name != pkg || doc.Version != version {
		return nil, fmt.Errorf("%s 给的是 %s@%s，不是要的 %s@%s", reg.Name, doc.Name, doc.Version, pkg, version)
	}
	integrity := strings.TrimSpace(doc.Dist.Integrity)
	b64, ok := strings.CutPrefix(integrity, "sha512-")
	if !ok {
		return nil, fmt.Errorf("%s：%s@%s 没有 sha512 完整性校验值（%q）", reg.Name, pkg, version, integrity)
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(raw) != 64 {
		return nil, fmt.Errorf("%s：%s@%s 的 sha512 校验值格式不对", reg.Name, pkg, version)
	}
	if err := verifyNpmIntegrity(ctx, client, pkg, version, integrity, doc.Dist.Signatures); err != nil {
		return nil, fmt.Errorf("%s（%s）：%s@%s 的校验值没法确认是 npm 官方的（%w），不下载", reg.Name, reg.Base, pkg, version, err)
	}
	unscoped := pkg
	if i := strings.LastIndex(pkg, "/"); i >= 0 {
		unscoped = pkg[i+1:]
	}
	return &NpmDist{
		Version:    version,
		TarballURL: strings.TrimSuffix(reg.Base, "/") + "/" + pkg + "/-/" + unscoped + "-" + version + ".tgz",
		SHA512:     "sha512:" + hex.EncodeToString(raw),
	}, nil
}
