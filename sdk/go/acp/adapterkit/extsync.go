package adapterkit

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode"
)

// ResolveBaseRuntimeID returns `explicitBaseID` when non-empty; otherwise derives the base runtime ID
// from `runtimeID` (stripping any `<base>--<derived>` suffix).
func ResolveBaseRuntimeID(runtimeID, explicitBaseID string) string {
	if b := strings.ToLower(strings.TrimSpace(explicitBaseID)); b != "" {
		return b
	}
	r := strings.ToLower(strings.TrimSpace(runtimeID))
	if base, _, ok := strings.Cut(r, "--"); ok && strings.TrimSpace(base) != "" {
		return strings.TrimSpace(base)
	}
	return r
}

// SlugifyExternalName maps an external skill folder or MCP server name into a valid Vantaloom identifier
// (`[a-z0-9-]`, max 32 chars) without ever dropping Unicode/Chinese names or colliding mixed-Unicode names:
//   - Pure ASCII names (`"github"`, `"my_skill_1"`) -> `"github"`, `"my-skill-1"`
//   - Pure non-ASCII names (`"代码审查"`) -> `"ext-" + sha256[:8]`
//   - Mixed ASCII + non-ASCII (`"mcp-代码审查"`) -> `"<ascii>-" + sha256[:6]` (capped at 32 chars)
func SlugifyExternalName(origin string) string {
	trimmed := strings.TrimSpace(origin)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	lastDash := false
	hasNonASCII := false
	for _, r := range strings.ToLower(trimmed) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		case r > unicode.MaxASCII:
			hasNonASCII = true
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		default:
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	ascii := strings.Trim(b.String(), "-")
	if !hasNonASCII {
		if len(ascii) > 32 {
			ascii = strings.TrimRight(ascii[:32], "-")
		}
		return ascii
	}

	sum := sha256.Sum256([]byte(trimmed))
	digest := hex.EncodeToString(sum[:])
	if ascii == "" {
		return "ext-" + digest[:8]
	}
	suffix := "-" + digest[:6]
	maxPrefix := 32 - len(suffix)
	if len(ascii) > maxPrefix {
		ascii = strings.TrimRight(ascii[:maxPrefix], "-")
	}
	if ascii == "" {
		return "ext-" + digest[:8]
	}
	return ascii + suffix
}

// DisambiguatedExternalName builds a deterministic Vantaloom identifier (`<= 32` chars) when an external
// item collides with another external item or with an own Vantaloom item.
func DisambiguatedExternalName(slug, primarySource string, colliding bool, ownHas func(string) bool) string {
	own := func(n string) bool {
		return ownHas != nil && ownHas(n)
	}
	if !colliding && !own(slug) {
		return slug
	}
	src := SlugifyExternalName(primarySource)
	if src == "" {
		src = "ext"
	}
	suffix := "--" + src
	maxBase := 32 - len(suffix)
	base := slug
	if maxBase < 4 {
		base = slug
		if len(base) > 16 {
			base = base[:16]
		}
		cand := strings.TrimRight(base, "-") + "--" + src
		if len(cand) > 32 {
			cand = strings.TrimRight(cand[:32], "-")
		}
		return cand
	}
	if len(base) > maxBase {
		base = strings.TrimRight(base[:maxBase], "-")
	}
	cand := base + suffix
	if !own(cand) {
		return cand
	}
	altSuffix := "-ext"
	if len(cand)+len(altSuffix) <= 32 {
		return cand + altSuffix
	}
	return strings.TrimRight(cand[:32-len(altSuffix)], "-") + altSuffix
}
