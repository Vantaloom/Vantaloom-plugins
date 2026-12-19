package node

import (
	"net/url"
	"path"
	"strings"
)

func isASCIIAlphaByte(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

// unwrapIncomingPathAnyOS strips `file://` URI wrappers, Windows `\\?\` / `\\.\` / `\\?\UNC\` extended device
// prefixes, and leading `/` or `\` before Windows drive letters (`/D:/...`) independently of the caller host OS,
// keeping Stage-1 remote mount checks aligned with Stage-2 `harness.SanitizeIncomingAgentPath`.
func unwrapIncomingPathAnyOS(raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(p), "file://") {
		if u, err := url.Parse(p); err == nil {
			up := u.Path
			if unesc, uErr := url.PathUnescape(up); uErr == nil {
				up = unesc
			}
			switch {
			case len(u.Host) == 2 && isASCIIAlphaByte(u.Host[0]) && u.Host[1] == ':':
				p = u.Host + up
			case u.Host != "" && !strings.EqualFold(u.Host, "localhost"):
				p = `\\` + u.Host + strings.ReplaceAll(up, "/", `\`)
			case len(up) >= 3 && up[0] == '/' && isASCIIAlphaByte(up[1]) && up[2] == ':':
				p = up[1:]
			default:
				p = up
			}
		}
	}
	normSlash := strings.ReplaceAll(p, "/", `\`)
	switch {
	case len(normSlash) >= 8 && (strings.EqualFold(normSlash[:8], `\\?\UNC\`) || strings.EqualFold(normSlash[:8], `\\.\UNC\`)):
		p = `\\` + p[8:]
	case len(normSlash) >= 4 && (normSlash[:4] == `\\?\` || normSlash[:4] == `\\.\`):
		p = p[4:]
	case len(p) >= 2 && ((p[0] == '/' && p[1] == '\\') || (p[0] == '\\' && p[1] == '/')):
		p = `\\` + p[2:]
	}
	for len(p) >= 3 && (p[0] == '/' || p[0] == '\\') && isASCIIAlphaByte(p[1]) && p[2] == ':' {
		p = p[1:]
	}
	if len(p) == 2 && isASCIIAlphaByte(p[0]) && p[1] == ':' {
		p += `\`
	}
	return p
}

func hasDriveColonNoSlash(s string) bool {
	return len(s) >= 3 && isASCIIAlphaByte(s[0]) && s[1] == ':' && s[2] != '/' && s[2] != '\\'
}

func isWindowsStylePath(raw string) bool {
	s := unwrapIncomingPathAnyOS(raw)
	if strings.HasPrefix(s, `\\`) {
		return true
	}
	return len(s) >= 2 && isASCIIAlphaByte(s[0]) && s[1] == ':'
}

func isWindowsAbsPath(raw string) bool {
	s := unwrapIncomingPathAnyOS(raw)
	if strings.HasPrefix(s, `\\`) || (len(s) >= 2 && s[0] == '/' && s[1] == '/') {
		return true
	}
	return len(s) >= 3 && isASCIIAlphaByte(s[0]) && s[1] == ':' && (s[2] == '\\' || s[2] == '/')
}

func cleanWindowsUNC(norm string) string {
	trimmed := strings.TrimLeft(norm, "/")
	if trimmed == "" {
		return `\\`
	}
	slash1 := strings.IndexByte(trimmed, '/')
	if slash1 < 0 {
		return `\\` + trimmed
	}
	server := trimmed[:slash1]
	afterServer := strings.TrimLeft(trimmed[slash1+1:], "/")
	if afterServer == "" {
		return `\\` + server
	}
	slash2 := strings.IndexByte(afterServer, '/')
	if slash2 < 0 {
		return `\\` + server + `\` + afterServer
	}
	share := afterServer[:slash2]
	cleanedRest := path.Clean(afterServer[slash2:])
	if cleanedRest == "/" || cleanedRest == "." {
		return `\\` + server + `\` + share
	}
	return `\\` + server + `\` + share + strings.ReplaceAll(cleanedRest, "/", `\`)
}

// CleanPathAnyOS cleans a POSIX or Windows path according to the path's OWN syntax rather than the host OS,
// preventing Windows hosts from turning `/srv/app` into `\srv\app` and Linux hosts from mangling `D:\repo`.
func CleanPathAnyOS(raw string) string {
	s := unwrapIncomingPathAnyOS(raw)
	if s == "" {
		return ""
	}
	if isWindowsStylePath(s) {
		norm := strings.ReplaceAll(s, `\`, `/`)
		if strings.HasPrefix(s, `\\`) {
			return cleanWindowsUNC(norm)
		}
		drive := norm[:2]
		rest := norm[2:]
		if !strings.HasPrefix(rest, "/") {
			rest = "/" + rest
		}
		cleaned := path.Clean(rest)
		if cleaned == "/" {
			return drive + `\`
		}
		return drive + strings.ReplaceAll(cleaned, "/", `\`)
	}
	return path.Clean(strings.ReplaceAll(s, `\`, `/`))
}

// JoinPathAnyOS resolves `rel` against `base` without calling host-OS `filepath.IsAbs` / `filepath.Join`.
// On Windows-style `base`, single-leading-slash paths (`/ro/...`, `\ro\...`, `/../mnt/ro/...`) join onto `base`'s drive/dir
// just like Windows `filepath.Join`, while drive-qualified (`D:\...`) and UNC (`\\...`, `//...`) paths short-circuit as absolute.
func JoinPathAnyOS(base, rel string) string {
	r := unwrapIncomingPathAnyOS(rel)
	b := unwrapIncomingPathAnyOS(base)
	if r == "" {
		return CleanPathAnyOS(b)
	}
	if b == "" {
		return CleanPathAnyOS(r)
	}
	if isWindowsStylePath(b) {
		if isWindowsAbsPath(r) {
			if len(r) >= 2 && r[0] == '/' && r[1] == '/' {
				return CleanPathAnyOS(`\\` + strings.TrimLeft(r, "/"))
			}
			return CleanPathAnyOS(r)
		}
		if hasDriveColonNoSlash(r) {
			asDriveRoot := CleanPathAnyOS(r[:2] + `\` + r[2:])
			if PathEqualOrDescendantAnyOS(b, asDriveRoot) {
				return asDriveRoot
			}
			if len(b) >= 2 && strings.EqualFold(b[:2], r[:2]) {
				r = r[2:]
			} else {
				return asDriveRoot
			}
		}
		cleanedB := CleanPathAnyOS(b)
		cleanRel := strings.TrimLeft(strings.ReplaceAll(r, `\`, `/`), "/")
		if strings.HasPrefix(cleanedB, `\\`) {
			if cleanRel == "" {
				return cleanedB
			}
			return CleanPathAnyOS(strings.TrimRight(cleanedB, `\`) + `\` + strings.ReplaceAll(cleanRel, "/", `\`))
		}
		cleanBase := strings.TrimRight(strings.ReplaceAll(cleanedB, `\`, `/`), "/")
		return CleanPathAnyOS(cleanBase + "/" + cleanRel)
	}
	if IsAbsAnyOS(r) {
		return CleanPathAnyOS(r)
	}
	cleanBase := strings.TrimRight(CleanPathAnyOS(b), "/")
	cleanRel := strings.TrimLeft(strings.ReplaceAll(r, `\`, `/`), "/")
	if cleanBase == "" {
		return CleanPathAnyOS("/" + cleanRel)
	}
	return CleanPathAnyOS(cleanBase + "/" + cleanRel)
}

// IsAbsAnyOS reports whether p is an absolute path on either POSIX (/...) or Windows (C:\..., C:/..., \\server\share, file://, \\?\, /D:/).
func IsAbsAnyOS(p string) bool {
	s := unwrapIncomingPathAnyOS(p)
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, `\\`) {
		return true
	}
	return len(s) >= 3 && isASCIIAlphaByte(s[0]) && s[1] == ':' && (s[2] == '\\' || s[2] == '/')
}

// IsStrictDescendantPathAnyOS reports whether `child` is strictly inside `base` (not equal to `base` and not escaping it)
// under either POSIX or Windows path syntax without relying on the caller host's `filepath.Clean`.
func IsStrictDescendantPathAnyOS(base, child string) bool {
	normBase, winBase, okB := normalizedComparablePathAnyOS(base)
	normChild, winChild, okC := normalizedComparablePathAnyOS(child)
	if !okB || !okC || winBase != winChild || normChild == normBase {
		return false
	}
	prefix := normBase + "/"
	if normBase == "/" {
		prefix = "/"
	}
	return strings.HasPrefix(normChild, prefix) && len(normChild) > len(prefix)
}

func normalizedComparablePathAnyOS(raw string) (norm string, isWin bool, ok bool) {
	cleaned := CleanPathAnyOS(raw)
	if cleaned == "" {
		return "", false, false
	}
	isWin = isWindowsStylePath(cleaned)
	norm = strings.ReplaceAll(cleaned, `\`, `/`)
	if isWin {
		norm = strings.ToLower(norm)
	}
	if norm != "/" {
		norm = strings.TrimRight(norm, "/")
	}
	return norm, isWin, true
}

// PathEqualOrDescendantAnyOS reports whether `candidate` equals `root` or lies strictly inside `root`
// under either POSIX or Windows path syntax without relying on the caller host's `filepath.Clean`.
func PathEqualOrDescendantAnyOS(root, candidate string) bool {
	normRoot, winRoot, okR := normalizedComparablePathAnyOS(root)
	normCand, winCand, okC := normalizedComparablePathAnyOS(candidate)
	if !okR || !okC || winRoot != winCand {
		return false
	}
	if normCand == normRoot {
		return true
	}
	if normRoot == "/" {
		return strings.HasPrefix(normCand, "/") && len(normCand) > 1
	}
	return strings.HasPrefix(normCand, normRoot+"/")
}

// IsBlockedByReadOnlyMountAnyOS reports whether `candidatePath` falls inside any `readOnlyRoots` entry
// unless overridden by a strictly deeper (more specific) `writableRoots` entry.
// Missing-slash Windows drive forms (`D:mnt/ro/...`, `/D:mnt/ro/...`, `file:///D:mnt/ro/...`, `D:ro/...`) are checked
// under both `SanitizeIncomingAgentPath` drive-root coercion (`D:\...`) and Windows drive-relative resolution.
func IsBlockedByReadOnlyMountAnyOS(candidatePath string, writableRoots, readOnlyRoots []string) bool {
	if len(readOnlyRoots) == 0 || strings.TrimSpace(candidatePath) == "" {
		return false
	}
	if s := unwrapIncomingPathAnyOS(candidatePath); hasDriveColonNoSlash(s) {
		if isBlockedSingleCandidateAnyOS(s[:2]+`\`+s[2:], writableRoots, readOnlyRoots) {
			return true
		}
		for _, rw := range writableRoots {
			uRW := unwrapIncomingPathAnyOS(rw)
			if len(uRW) >= 2 && strings.EqualFold(uRW[:2], s[:2]) {
				if isBlockedSingleCandidateAnyOS(JoinPathAnyOS(uRW, s[2:]), writableRoots, readOnlyRoots) {
					return true
				}
			}
		}
		for _, ro := range readOnlyRoots {
			uRO := unwrapIncomingPathAnyOS(ro)
			if len(uRO) >= 2 && strings.EqualFold(uRO[:2], s[:2]) && PathEqualOrDescendantAnyOS(uRO, s[:2]+`\`+s[2:]) {
				return true
			}
		}
		return false
	}
	if s := unwrapIncomingPathAnyOS(candidatePath); len(s) >= 2 && s[0] == '/' && s[1] == '/' {
		if isBlockedSingleCandidateAnyOS(`\\`+strings.TrimLeft(s, "/"), writableRoots, readOnlyRoots) {
			return true
		}
	}
	return isBlockedSingleCandidateAnyOS(candidatePath, writableRoots, readOnlyRoots)
}

// IsArgPathBlockedByReadOnlyMountAnyOS evaluates `rawCand` BEFORE pre-joining onto `primaryWritableRoot`
// (so missing-slash Windows drive forms like `D:mnt/ro/secret.txt` on multi-root targets `["D:\\work", "D:\\mnt"]`
// are checked across all roots instead of being clobbered into `D:\work\mnt\ro\secret.txt`), and then also evaluates
// `JoinPathAnyOS(primaryWritableRoot, rawCand)` (which preserves genuinely absolute paths for `primaryWritableRoot`'s OS
// while resolving Windows single-leading-slash `/ro/...` and `/../mnt/ro/...` against Windows `primaryWritableRoot`).
func IsArgPathBlockedByReadOnlyMountAnyOS(rawCand, primaryWritableRoot string, writableRoots, readOnlyRoots []string) bool {
	trimmed := strings.TrimSpace(rawCand)
	if len(readOnlyRoots) == 0 || trimmed == "" {
		return false
	}
	if IsBlockedByReadOnlyMountAnyOS(trimmed, writableRoots, readOnlyRoots) {
		return true
	}
	if strings.TrimSpace(primaryWritableRoot) != "" {
		if IsBlockedByReadOnlyMountAnyOS(JoinPathAnyOS(primaryWritableRoot, trimmed), writableRoots, readOnlyRoots) {
			return true
		}
	}
	return false
}

func isBlockedSingleCandidateAnyOS(candidatePath string, writableRoots, readOnlyRoots []string) bool {
	bestRO := -1
	for _, ro := range readOnlyRoots {
		if PathEqualOrDescendantAnyOS(ro, candidatePath) {
			if normRO, _, ok := normalizedComparablePathAnyOS(ro); ok && len(normRO) > bestRO {
				bestRO = len(normRO)
			}
		}
	}
	if bestRO < 0 {
		return false
	}
	bestRW := -1
	for _, rw := range writableRoots {
		if PathEqualOrDescendantAnyOS(rw, candidatePath) {
			if normRW, _, ok := normalizedComparablePathAnyOS(rw); ok && len(normRW) > bestRW {
				bestRW = len(normRW)
			}
		}
	}
	return bestRO >= bestRW
}
