package adapterkit

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// L42 + L84 ①: release metadata lookups shared by the adapters.
// Instead of anonymous `api.github.com` (capped at 60 requests/hour per shared egress IP), GitHub release lookups
// use `github.com/<repo>/releases/latest` (302 redirect -> tag) and `github.com/<repo>/releases/expanded_assets/<tag>`
// (official `sha256:<hex>` digests, plus automatic `.sha256` / `SHA256SUMS` attachment download when a release stores
// checksums in sidecar files). Every request goes through the HTTP client built from the agent's configured proxy,
// and nothing is ever installed without an official SHA-256 checksum.

// GitHubWebBase is GitHub's web host (a variable so offline tests point it at an httptest.Server).
var GitHubWebBase = "https://github.com"

const metadataTimeout = 45 * time.Second

// ErrNotFound: the metadata host answered 404 (no such release / version / platform).
var ErrNotFound = errors.New("not found")

// GetMetadata GETs a small metadata document (≤ 8 MiB); a non-200 answer is an error carrying clear diagnostics
// (ErrNotFound for 404, rate-limit reset wall-clock time for 403/429).
func GetMetadata(ctx context.Context, client *http.Client, rawURL, accept string) ([]byte, error) {
	if client == nil {
		return nil, errors.New("未提供用于查询发布信息的 HTTP 客户端")
	}
	rctx, cancel := context.WithTimeout(ctx, metadataTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	req.Header.Set("User-Agent", "vantaloom-acp-installer")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 %s 失败（请检查网络或代理设置）: %w", rawURL, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("读取 %s 响应失败: %w", rawURL, err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("GET %s: %w", rawURL, ErrNotFound)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, formatHTTPLookupError(rawURL, resp, body)
	}
	return body, nil
}

func formatHTTPLookupError(rawURL string, resp *http.Response, body []byte) error {
	text := strings.TrimSpace(string(body))
	if len(text) > 300 {
		text = text[:300] + "…"
	}
	lower := strings.ToLower(text)
	isRateLimit := resp.StatusCode == http.StatusTooManyRequests ||
		(resp.StatusCode == http.StatusForbidden && (resp.Header.Get("X-RateLimit-Remaining") == "0" ||
			resp.Header.Get("Retry-After") != "" ||
			strings.Contains(lower, "rate limit") ||
			strings.Contains(lower, "secondary rate")))
	if isRateLimit {
		resetHint := parseRateLimitResetHint(resp.Header)
		if text != "" {
			return fmt.Errorf("访问 %s 被限流（%s%s）: %s", rawURL, resp.Status, resetHint, text)
		}
		return fmt.Errorf("访问 %s 被限流（%s%s）", rawURL, resp.Status, resetHint)
	}
	if text != "" {
		return fmt.Errorf("GET %s 返回 %s: %s", rawURL, resp.Status, text)
	}
	return fmt.Errorf("GET %s 返回 %s", rawURL, resp.Status)
}

func parseRateLimitResetHint(h http.Header) string {
	if ra := strings.TrimSpace(h.Get("Retry-After")); ra != "" {
		if secs, err := strconv.ParseInt(ra, 10, 64); err == nil && secs > 0 {
			return fmt.Sprintf("，预计 %d 秒后恢复", secs)
		}
	}
	if rst := strings.TrimSpace(h.Get("X-RateLimit-Reset")); rst != "" {
		if unixSec, err := strconv.ParseInt(rst, 10, 64); err == nil && unixSec > 0 {
			t := time.Unix(unixSec, 0).Local()
			return fmt.Sprintf("，限额将于 %s 重置", t.Format("15:04:05"))
		}
	}
	return ""
}

// GitHubRelease is the release metadata read by ACP binary installers.
type GitHubRelease struct {
	TagName string        `json:"tag_name"`
	Assets  []GitHubAsset `json:"assets"`
}

type GitHubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
	Size               int64  `json:"size"`
}

// FetchGitHubRelease resolves repo's latest release (via 302 redirect on `/releases/latest` when tag == "")
// and reads its assets and official SHA-256 digests from `/releases/expanded_assets/<tag>` without touching
// `api.github.com`. If an archive asset has no inline digest on the release page, sidecar checksum attachments
// (`SHA256SUMS`, `checksums.txt`, `<asset>.sha256`) on the same release are downloaded automatically.
func FetchGitHubRelease(ctx context.Context, client *http.Client, repo, tag string) (*GitHubRelease, error) {
	if client == nil {
		return nil, errors.New("未提供用于查询 GitHub 发布的 HTTP 客户端")
	}
	base := strings.TrimRight(strings.TrimSpace(GitHubWebBase), "/")
	tag = strings.TrimSpace(tag)
	if tag == "" {
		resolved, err := resolveLatestGitHubTag(ctx, client, base, repo)
		if err != nil {
			return nil, err
		}
		tag = resolved
	}
	expandedURL := base + "/" + repo + "/releases/expanded_assets/" + url.PathEscape(tag)
	body, err := GetMetadata(ctx, client, expandedURL, "text/html")
	if err != nil {
		return nil, err
	}
	assets := parseExpandedAssetsHTML(base, string(body))
	if len(assets) == 0 {
		return nil, fmt.Errorf("GitHub 发布 %s (%s) 未列出任何可下载附件", repo, tag)
	}
	rel := &GitHubRelease{
		TagName: tag,
		Assets:  assets,
	}
	populateSidecarChecksums(ctx, client, rel)
	return rel, nil
}

func resolveLatestGitHubTag(ctx context.Context, client *http.Client, base, repo string) (string, error) {
	latestURL := base + "/" + repo + "/releases/latest"
	noRedirect := *client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	rctx, cancel := context.WithTimeout(ctx, metadataTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "vantaloom-acp-installer")
	resp, err := noRedirect.Do(req)
	if err != nil {
		return "", fmt.Errorf("查询 %s 最新版本跳转失败（请检查网络或代理设置）: %w", repo, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))

	if resp.StatusCode == http.StatusNotFound {
		return "", fmt.Errorf("GET %s: %w", latestURL, ErrNotFound)
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		loc := strings.TrimSpace(resp.Header.Get("Location"))
		if tag := extractTagFromReleaseURL(loc); tag != "" {
			return tag, nil
		}
		return "", fmt.Errorf("GitHub %s 最新版本跳转地址异常: %q", repo, loc)
	}
	if resp.StatusCode == http.StatusOK && resp.Request != nil && resp.Request.URL != nil {
		if tag := extractTagFromReleaseURL(resp.Request.URL.String()); tag != "" {
			return tag, nil
		}
	}
	return "", formatHTTPLookupError(latestURL, resp, body)
}

func extractTagFromReleaseURL(rawLoc string) string {
	const marker = "/releases/tag/"
	u, err := url.Parse(rawLoc)
	pathStr := rawLoc
	if err == nil && u.Path != "" {
		pathStr = u.Path
	}
	_, after, ok := strings.Cut(pathStr, marker)
	if !ok {
		return ""
	}
	seg := strings.Trim(after, "/")
	if idx := strings.IndexByte(seg, '/'); idx >= 0 {
		seg = seg[:idx]
	}
	decoded, err := url.PathUnescape(seg)
	if err == nil && decoded != "" {
		return decoded
	}
	return seg
}

var (
	liBlockRe       = regexp.MustCompile(`(?is)<li\b[^>]*>(.*?)</li>`)
	downloadHrefRe  = regexp.MustCompile(`(?i)href="([^"]*/releases/download/[^"]+)"`)
	sha256DigestRe  = regexp.MustCompile(`(?i)\bsha256:([0-9a-f]{64})\b`)
	hex64LineToken  = regexp.MustCompile(`(?i)^([0-9a-f]{64})\b`)
)

func parseExpandedAssetsHTML(base, doc string) []GitHubAsset {
	blocks := liBlockRe.FindAllStringSubmatch(doc, -1)
	var out []GitHubAsset
	seen := map[string]bool{}
	for _, b := range blocks {
		chunk := b[1]
		hm := downloadHrefRe.FindStringSubmatch(chunk)
		if len(hm) < 2 {
			continue
		}
		href := html.UnescapeString(strings.TrimSpace(hm[1]))
		name := assetNameFromDownloadHref(href)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		dlURL := href
		if strings.HasPrefix(href, "/") {
			dlURL = base + href
		}
		digest := ""
		if dm := sha256DigestRe.FindStringSubmatch(chunk); len(dm) >= 2 {
			digest = "sha256:" + strings.ToLower(dm[1])
		}
		out = append(out, GitHubAsset{
			Name:               name,
			BrowserDownloadURL: dlURL,
			Digest:             digest,
		})
	}
	return out
}

func assetNameFromDownloadHref(href string) string {
	u, err := url.Parse(href)
	p := href
	if err == nil && u.Path != "" {
		p = u.Path
	}
	idx := strings.LastIndexByte(p, '/')
	if idx < 0 || idx+1 >= len(p) {
		return ""
	}
	raw := p[idx+1:]
	if unescaped, err := url.PathUnescape(raw); err == nil && unescaped != "" {
		return unescaped
	}
	return raw
}

func isChecksumManifestName(name string) bool {
	switch strings.ToLower(name) {
	case "sha256sums", "sha256sums.txt", "checksums.txt", "checksums.sha256", "sha256.txt":
		return true
	}
	return false
}

func isSidecarChecksumAsset(name string) bool {
	low := strings.ToLower(name)
	return isChecksumManifestName(low) || strings.HasSuffix(low, ".sha256") || strings.HasSuffix(low, ".sha256sum")
}

func populateSidecarChecksums(ctx context.Context, client *http.Client, rel *GitHubRelease) {
	byName := make(map[string]*GitHubAsset, len(rel.Assets))
	needAny := false
	for i := range rel.Assets {
		a := &rel.Assets[i]
		byName[a.Name] = a
		if a.Digest == "" && !isSidecarChecksumAsset(a.Name) {
			needAny = true
		}
	}
	if !needAny {
		return
	}

	// 1. Check release-wide SHA256SUMS / checksums.txt attachment first.
	for i := range rel.Assets {
		if !isChecksumManifestName(rel.Assets[i].Name) {
			continue
		}
		raw, err := GetMetadata(ctx, client, rel.Assets[i].BrowserDownloadURL, "text/plain")
		if err != nil {
			continue
		}
		for name, sum := range parseChecksumManifest(string(raw)) {
			if target, ok := byName[name]; ok && target.Digest == "" {
				target.Digest = "sha256:" + sum
			}
		}
	}

	// 2. Check per-asset `<asset>.sha256` / `<asset>.sha256sum` attachments.
	for i := range rel.Assets {
		a := &rel.Assets[i]
		if a.Digest != "" || isSidecarChecksumAsset(a.Name) {
			continue
		}
		for _, suffix := range []string{".sha256", ".sha256sum"} {
			sidecar, ok := byName[a.Name+suffix]
			if !ok {
				continue
			}
			raw, err := GetMetadata(ctx, client, sidecar.BrowserDownloadURL, "text/plain")
			if err != nil {
				continue
			}
			if sum := parseSingleAssetChecksum(string(raw), a.Name); sum != "" {
				a.Digest = "sha256:" + sum
				break
			}
		}
	}
}

func parseChecksumManifest(text string) map[string]string {
	out := map[string]string{}
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m := hex64LineToken.FindStringSubmatch(line)
		if len(m) < 2 {
			continue
		}
		sum := strings.ToLower(m[1])
		rest := strings.TrimSpace(line[len(m[1]):])
		rest = strings.TrimPrefix(rest, "*")
		rest = strings.TrimSpace(rest)
		rest = strings.TrimPrefix(rest, "./")
		if idx := strings.LastIndexByte(rest, '/'); idx >= 0 {
			rest = rest[idx+1:]
		}
		if rest != "" {
			out[rest] = sum
		}
	}
	return out
}

func parseSingleAssetChecksum(text, assetName string) string {
	if m := parseChecksumManifest(text); len(m) > 0 {
		if sum, ok := m[assetName]; ok {
			return sum
		}
	}
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) > 0 && len(fields[0]) == 64 {
		if _, err := hex.DecodeString(fields[0]); err == nil {
			return strings.ToLower(fields[0])
		}
	}
	return ""
}

// Asset is the named asset's download address and SHA-256. An asset without a sha256 digest is refused: nothing is
// installed unchecked.
func (r *GitHubRelease) Asset(name string) (downloadURL, sha256 string, err error) {
	for _, a := range r.Assets {
		if a.Name != name {
			continue
		}
		downloadURL = strings.TrimSpace(a.BrowserDownloadURL)
		if downloadURL == "" {
			return "", "", fmt.Errorf("release %s lists %s without a download address", r.TagName, name)
		}
		sum, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(a.Digest)), "sha256:")
		if !ok || len(sum) != 64 {
			return "", "", fmt.Errorf("release %s gives no SHA-256 for %s (digest %q)", r.TagName, name, a.Digest)
		}
		if _, err := hex.DecodeString(sum); err != nil {
			return "", "", fmt.Errorf("release %s gives a malformed SHA-256 for %s", r.TagName, name)
		}
		return downloadURL, sum, nil
	}
	return "", "", fmt.Errorf("release %s has no %s", r.TagName, name)
}

// ApplyMirrorPrefix puts a GitHub download address behind a prefix mirror (`https://<host>/<path>/` + original URL).
func ApplyMirrorPrefix(prefix, rawURL string) (string, error) {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return "", errors.New("选了 GitHub 镜像但没填镜像前缀")
	}
	u, err := url.Parse(prefix)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("镜像前缀 %q 不是 https:// 开头的地址", prefix)
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return prefix + rawURL, nil
}
