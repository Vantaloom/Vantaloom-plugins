package adapterkit

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	acphostv1 "vantaloom.dev/proto/gen/vantaloom/plugins/acp_host/v1"
	"vantaloom.dev/sdk/go/proc"
)

// L42 discovery order (which program is used):
//  1. the agent's / adapter's executable path (custom);
//  2. the launch alias (official track or a derived agent);
//  3. Vantaloom's own install (the host's extra bin dirs, acp-bins first) and the plugin's own bin folder (managed) —
//     ahead of PATH, so a program Vantaloom installed or updated is not shadowed by an older one on PATH;
//  4. PATH;
//  5. the vendor installers' folders (Spec.ExtraSearchDirs);
//  6. the package managers' global bin folders (PackageManagerBinDirs).

// searchPlan is where candidates are looked for: preferred (managed) before PATH, fallback after it.
func (h *Handler) searchPlan(extraBinDirs []string) (preferred, fallback []BinDir) {
	if pd := strings.TrimSpace(h.spec.PluginDataDir); pd != "" {
		preferred = append(preferred,
			BinDir{Path: filepath.Join(pd, "bin", runtime.GOOS+"-"+runtime.GOARCH), Origin: OriginManaged},
			BinDir{Path: filepath.Join(pd, "bin"), Origin: OriginManaged},
		)
	}
	for _, d := range extraBinDirs {
		preferred = append(preferred, BinDir{Path: d, Origin: OriginManaged})
	}
	if h.spec.ExtraSearchDirs != nil {
		for _, d := range h.spec.ExtraSearchDirs() {
			fallback = append(fallback, BinDir{Path: d, Origin: OriginVendor})
		}
	}
	fallback = append(fallback, PackageManagerBinDirs(currentToolEnv())...)
	return h.withSubdirs(preferred), h.withSubdirs(fallback)
}

func (h *Handler) withSubdirs(dirs []BinDir) []BinDir {
	if len(h.spec.BinarySubdirs) == 0 {
		return dirs
	}
	out := make([]BinDir, 0, len(dirs)*(1+len(h.spec.BinarySubdirs)))
	for _, d := range dirs {
		if strings.TrimSpace(d.Path) == "" {
			continue
		}
		out = append(out, d)
		for _, sub := range h.spec.BinarySubdirs {
			out = append(out, BinDir{Path: filepath.Join(d.Path, sub), Origin: d.Origin})
		}
	}
	return out
}

func binDirPaths(groups ...[]BinDir) []string {
	var out []string
	for _, g := range groups {
		for _, d := range g {
			out = append(out, d.Path)
		}
	}
	return out
}

// findCandidate looks for the spec's candidate names: every name in the preferred folders first, then PATH and the
// fallback folders. A PATH hit sitting in a known folder takes that folder's origin.
func findCandidate(names []string, preferred, fallback []BinDir) (path, origin string, ok bool) {
	for _, name := range names {
		for _, d := range preferred {
			if p, found := proc.FindExecutableInDirs(name, d.Path); found {
				return p, d.Origin, true
			}
		}
	}
	for _, name := range names {
		if strings.TrimSpace(name) == "" {
			continue
		}
		if p, err := exec.LookPath(name); err == nil && p != "" {
			return p, originOfDir(filepath.Dir(p), fallback), true
		}
		for _, d := range fallback {
			if p, found := proc.FindExecutableInDirs(name, d.Path); found {
				return p, d.Origin, true
			}
		}
	}
	return "", "", false
}

func originOfDir(dir string, known []BinDir) string {
	clean := filepath.Clean(dir)
	for _, d := range known {
		if strings.TrimSpace(d.Path) == "" {
			continue
		}
		same := filepath.Clean(d.Path) == clean
		if runtime.GOOS == "windows" {
			same = strings.EqualFold(filepath.Clean(d.Path), clean)
		}
		if same {
			return d.Origin
		}
	}
	return OriginPath
}

func resolveSingleBinary(candidate string, searchDirs []string) (string, bool) {
	c := strings.TrimSpace(candidate)
	if c == "" {
		return "", false
	}
	if found, ok := proc.ResolveExecutable(c, searchDirs...); ok {
		return found, true
	}
	if st, err := os.Stat(c); err == nil && !st.IsDir() {
		return c, true
	}
	return "", false
}

func splitAliasCommandLine(raw string) []string {
	var tokens []string
	var cur strings.Builder
	var quote rune
	for _, r := range strings.TrimSpace(raw) {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
		case r == ' ' || r == '\t':
			if cur.Len() > 0 {
				tokens = append(tokens, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

// binaryResolution is the program a describe / launch uses and how it was found.
type binaryResolution struct {
	path          string
	prefixArgs    []string
	installed     bool
	activeAlias   string
	aliasResolved bool
	origin        string
}

func (h *Handler) resolveBinary(extraBinDirs []string, ov *acphostv1.RuntimeOverrideConfig, useLaunchAlias bool) binaryResolution {
	preferred, fallback := h.searchPlan(extraBinDirs)
	searchDirs := binDirPaths(preferred, fallback)
	var r binaryResolution

	// 1. User-configured launch alias (scoped to Official Subscription track on base adapters, or derived standalone profiles)
	if ov != nil && strings.TrimSpace(ov.GetLaunchAlias()) != "" {
		r.activeAlias = strings.TrimSpace(ov.GetLaunchAlias())
		if useLaunchAlias {
			if found, ok := resolveSingleBinary(r.activeAlias, searchDirs); ok {
				r.path, r.installed, r.aliasResolved, r.origin = found, true, true, OriginAlias
				return r
			}
			parts := splitAliasCommandLine(r.activeAlias)
			if len(parts) > 0 {
				if found, ok := resolveSingleBinary(parts[0], searchDirs); ok {
					r.path, r.prefixArgs, r.installed, r.aliasResolved, r.origin = found, parts[1:], true, true, OriginAlias
					return r
				}
			}
			return r
		}
		if _, ok := resolveSingleBinary(r.activeAlias, searchDirs); ok {
			r.aliasResolved = true
		} else if parts := splitAliasCommandLine(r.activeAlias); len(parts) > 0 {
			if _, ok := resolveSingleBinary(parts[0], searchDirs); ok {
				r.aliasResolved = true
			}
		}
	}

	// 2. User-configured explicit executable path override
	if ov != nil && strings.TrimSpace(ov.GetExecutablePath()) != "" {
		if found, ok := resolveSingleBinary(ov.GetExecutablePath(), searchDirs); ok {
			r.path, r.installed, r.origin = found, true, OriginCustom
		}
		return r
	}

	// The adapter's own resolver (the built-in agent runs the adapter itself).
	if h.spec.ResolveExecutable != nil {
		if found, ok := h.spec.ResolveExecutable(searchDirs, ov); ok {
			r.path, r.installed, r.origin = found, true, OriginManaged
		}
		return r
	}

	// 3–6. Candidate names: managed folders, PATH, vendor folders, package managers.
	if found, origin, ok := findCandidate(h.spec.CandidateBins, preferred, fallback); ok {
		r.path, r.installed, r.origin = found, true, origin
	}
	return r
}

func (h *Handler) detectOfficialSubscription() (detected bool, hint string) {
	if h.spec.DetectOfficialSubscription != nil {
		if ok, msg := h.spec.DetectOfficialSubscription(); ok {
			return true, msg
		}
	}
	if len(h.spec.SubscriptionProbeRelPaths) == 0 {
		return false, ""
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return false, ""
	}
	for _, rel := range h.spec.SubscriptionProbeRelPaths {
		rel = strings.TrimSpace(rel)
		if rel == "" {
			continue
		}
		full := filepath.Join(home, filepath.FromSlash(rel))
		if st, err := os.Stat(full); err == nil && !st.IsDir() && st.Size() > 2 {
			return true, "~/" + filepath.ToSlash(rel)
		}
	}
	return false, ""
}

func (h *Handler) resolveOfficialModels() []*acphostv1.OfficialModelOption {
	if h.spec.DiscoverAgentCachedModels != nil {
		return h.spec.DiscoverAgentCachedModels()
	}
	return nil
}

func (h *Handler) resolveDefaultTrackMode(ov *acphostv1.RuntimeOverrideConfig, subDetected bool) acphostv1.AgentTrackMode {
	supportsDirect := h.spec.SupportsDirectEndpoint || h.spec.SupportsGatewayOverride
	if ov != nil && ov.GetDefaultTrackMode() != acphostv1.AgentTrackMode_AGENT_TRACK_MODE_UNSPECIFIED {
		req := ov.GetDefaultTrackMode()
		if req == acphostv1.AgentTrackMode_AGENT_TRACK_MODE_OFFICIAL_SUBSCRIPTION && h.spec.SupportsOfficialSubscription {
			return req
		}
		if req == acphostv1.AgentTrackMode_AGENT_TRACK_MODE_DIRECT_ENDPOINT && supportsDirect {
			return req
		}
		if req == acphostv1.AgentTrackMode_AGENT_TRACK_MODE_CUSTOM_GATEWAY && h.spec.SupportsGatewayOverride {
			return req
		}
	}
	if !h.spec.SupportsOfficialSubscription {
		return acphostv1.AgentTrackMode_AGENT_TRACK_MODE_CUSTOM_GATEWAY
	}
	if h.spec.DefaultTrackMode != acphostv1.AgentTrackMode_AGENT_TRACK_MODE_UNSPECIFIED {
		return h.spec.DefaultTrackMode
	}
	if subDetected || !h.spec.SupportsGatewayOverride {
		return acphostv1.AgentTrackMode_AGENT_TRACK_MODE_OFFICIAL_SUBSCRIPTION
	}
	return acphostv1.AgentTrackMode_AGENT_TRACK_MODE_CUSTOM_GATEWAY
}

func (h *Handler) resolveEffectiveTrackMode(requested acphostv1.AgentTrackMode, ov *acphostv1.RuntimeOverrideConfig, subDetected bool) (acphostv1.AgentTrackMode, error) {
	supportsDirect := h.spec.SupportsDirectEndpoint || h.spec.SupportsGatewayOverride
	switch requested {
	case acphostv1.AgentTrackMode_AGENT_TRACK_MODE_UNSPECIFIED:
		return h.resolveDefaultTrackMode(ov, subDetected), nil
	case acphostv1.AgentTrackMode_AGENT_TRACK_MODE_OFFICIAL_SUBSCRIPTION:
		if h.spec.SupportsOfficialSubscription {
			return requested, nil
		}
		return acphostv1.AgentTrackMode_AGENT_TRACK_MODE_UNSPECIFIED, fmt.Errorf("acp adapter %q does not support official subscription track", h.spec.RuntimeID)
	case acphostv1.AgentTrackMode_AGENT_TRACK_MODE_DIRECT_ENDPOINT:
		if supportsDirect {
			return requested, nil
		}
		return acphostv1.AgentTrackMode_AGENT_TRACK_MODE_UNSPECIFIED, fmt.Errorf("acp adapter %q does not support direct endpoint track", h.spec.RuntimeID)
	case acphostv1.AgentTrackMode_AGENT_TRACK_MODE_CUSTOM_GATEWAY:
		if h.spec.SupportsGatewayOverride || !h.spec.SupportsOfficialSubscription {
			return requested, nil
		}
		return acphostv1.AgentTrackMode_AGENT_TRACK_MODE_UNSPECIFIED, fmt.Errorf("acp adapter %q does not support custom gateway track", h.spec.RuntimeID)
	default:
		return acphostv1.AgentTrackMode_AGENT_TRACK_MODE_UNSPECIFIED, fmt.Errorf("unsupported track mode %v for acp adapter %q", requested, h.spec.RuntimeID)
	}
}
