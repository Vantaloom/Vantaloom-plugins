package adapterkit

import (
	"fmt"
	"slices"
	"strings"

	acphostv1 "vantaloom.dev/proto/gen/vantaloom/plugins/acp_host/v1"
)

// L42: where an agent's program can be downloaded from. Ids are a fixed vocabulary the workbench translates.
const (
	// SourceOfficial: the vendor's own release host (Claude Code's downloads.claude.ai, Antigravity's signed manifest).
	SourceOfficial = "official"
	// SourceGitHub: the vendor's GitHub releases (Codex, pi), checksum from the release API's asset digest.
	SourceGitHub = "github"
	// SourceGitHubMirror: the same GitHub asset through a user-given prefix mirror; the checksum still comes from GitHub.
	SourceGitHubMirror = "github-mirror"
	// npm sources (L54 ④, npm_registry.go): the vendor's native npm package from one registry — npmmirror (the id stays
	// "npm-mirror" so L42's saved choice keeps working), Tencent Cloud, Huawei Cloud, or the official registry; the
	// checksum is trusted through npm's registry signature.
	SourceNpmMirror   = "npm-mirror"
	SourceNpmTencent  = "npm-tencent"
	SourceNpmHuawei   = "npm-huawei"
	SourceNpmOfficial = "npm"
)

// InstallSource is one download source of an agent (Spec.InstallSources; the first one is the default best plan).
type InstallSource struct {
	ID                 string
	Channels           []string
	DefaultChannel     string
	NeedsMirrorPrefix  bool
	SupportsVersionPin bool
}

// DownloadQuery is what the host asks ResolveDownload for: the platform and the user's choices ("" = default).
type DownloadQuery struct {
	Goos         string
	Goarch       string
	Source       string
	Channel      string
	Version      string
	MirrorPrefix string
}

// ResolvedQuery is a DownloadQuery with the source and channel filled in and checked against the spec's sources.
type ResolvedQuery struct {
	DownloadQuery
	SourceSpec InstallSource
}

// resolveQuery fills the defaults and rejects what the chosen source cannot do (no silent fallback to another source).
func resolveQuery(sources []InstallSource, q DownloadQuery) (ResolvedQuery, error) {
	if len(sources) == 0 {
		return ResolvedQuery{}, fmt.Errorf("this agent declares no download source")
	}
	q.Source = strings.TrimSpace(q.Source)
	q.Channel = strings.TrimSpace(q.Channel)
	q.Version = strings.TrimPrefix(strings.TrimSpace(q.Version), "v")
	q.MirrorPrefix = strings.TrimSpace(q.MirrorPrefix)
	src := sources[0]
	if q.Source != "" {
		i := slices.IndexFunc(sources, func(s InstallSource) bool { return s.ID == q.Source })
		if i < 0 {
			return ResolvedQuery{}, fmt.Errorf("下载来源 %q 不适用于这个智能体", q.Source)
		}
		src = sources[i]
	}
	q.Source = src.ID
	if len(src.Channels) == 0 {
		if q.Channel != "" {
			return ResolvedQuery{}, fmt.Errorf("下载来源 %q 没有渠道可选（给了 %q）", src.ID, q.Channel)
		}
	} else {
		if q.Channel == "" {
			q.Channel = src.DefaultChannel
		}
		if !slices.Contains(src.Channels, q.Channel) {
			return ResolvedQuery{}, fmt.Errorf("下载来源 %q 没有渠道 %q", src.ID, q.Channel)
		}
	}
	if q.Version != "" {
		if !src.SupportsVersionPin {
			return ResolvedQuery{}, fmt.Errorf("下载来源 %q 只提供最新版，不能指定版本 %s", src.ID, q.Version)
		}
		if ParseVersion(q.Version) != q.Version {
			return ResolvedQuery{}, fmt.Errorf("版本号 %q 不是 x.y.z 的形式", q.Version)
		}
	}
	if src.NeedsMirrorPrefix {
		if _, err := ApplyMirrorPrefix(q.MirrorPrefix, "https://github.com/x"); err != nil {
			return ResolvedQuery{}, err
		}
	} else {
		q.MirrorPrefix = ""
	}
	return ResolvedQuery{DownloadQuery: q, SourceSpec: src}, nil
}

func installSourcesProto(in []InstallSource) []*acphostv1.AgentInstallSource {
	if len(in) == 0 {
		return nil
	}
	out := make([]*acphostv1.AgentInstallSource, 0, len(in))
	for _, s := range in {
		out = append(out, &acphostv1.AgentInstallSource{
			Id:                 s.ID,
			Channels:           slices.Clone(s.Channels),
			DefaultChannel:     s.DefaultChannel,
			NeedsMirrorPrefix:  s.NeedsMirrorPrefix,
			SupportsVersionPin: s.SupportsVersionPin,
		})
	}
	return out
}
