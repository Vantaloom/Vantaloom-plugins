package harness

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"vantaloom.dev/sdk/go/fsutil"
)

func isHTTPURLStr(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

func buildReadOrExploreFiles(
	inputObj map[string]any,
	rec ReconstructedArtifact,
	title string,
	isExplore bool,
	defaultRoot string,
	workspaceRoots []string,
) []AssimilatedFile {
	var files []AssimilatedFile
	seen := make(map[string]struct{})
	lineRange := formatReadLineRange(inputObj)

	addPath := func(raw string, locLine int) {
		raw = strings.TrimSpace(raw)
		if raw == "" || isHTTPURLStr(raw) {
			return
		}
		resolved := normalizeWorkspaceFilePath(raw, defaultRoot, workspaceRoots)
		slashed := filepath.ToSlash(filepath.Clean(resolved))
		key := strings.ToLower(strings.TrimRight(slashed, "/"))
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		name := filepath.Base(resolved)
		if isExplore {
			name = displayRelOrBase(resolved, defaultRoot, true)
		}
		lines := lineRange
		if lines == "" && locLine > 1 {
			lines = strconv.Itoa(locLine)
		}
		files = append(files, AssimilatedFile{
			ID:    "f-" + strconv.Itoa(len(files)+1),
			Name:  name,
			Path:  slashed,
			Lines: lines,
		})
	}

	if p := firstMapString(inputObj, "file_path", "path", "target_file", "filePath", "absolutePath", "notebook_path", "notebookPath", "image_path", "imagePath", "directoryPath", "directory", "dir"); p != "" {
		addPath(p, firstMapInt(inputObj, "offset", "start_line", "line", "startLine"))
	}
	for _, loc := range rec.Locations {
		addPath(loc.Path, loc.Line)
	}
	if len(files) == 0 {
		cleaned := stripLeadingVerb(title, "read", "reading", "view", "ls", "list", "explore", "读取", "探索")
		if !isHTTPURLStr(cleaned) && looksLikeFilePath(cleaned) {
			addPath(cleaned, 0)
		}
	}
	return files
}

// skillOfManifestRead: a plain read of one `SKILL.md` loads that skill; the skill's name is its folder.
func skillOfManifestRead(files []AssimilatedFile, actionLabel string) (string, bool) {
	if actionLabel != "读取" || len(files) != 1 || !strings.EqualFold(filepath.Base(files[0].Path), "SKILL.md") {
		return "", false
	}
	dir := filepath.Base(filepath.Dir(filepath.FromSlash(files[0].Path)))
	if dir == "" || dir == "." || dir == string(filepath.Separator) {
		return "", false
	}
	return dir, true
}

func formatReadLineRange(inputObj map[string]any) string {
	start := firstMapInt(inputObj, "offset", "start_line", "line", "startLine")
	end := firstMapInt(inputObj, "end_line", "endLine")
	limit := firstMapInt(inputObj, "limit", "max_lines")
	if start > 0 && end >= start {
		return fmt.Sprintf("%d-%d", start, end)
	}
	if start > 0 && limit > 0 {
		return fmt.Sprintf("%d-%d", start, start+limit-1)
	}
	if start > 1 {
		return strconv.Itoa(start)
	}
	return ""
}

func isFreeformPatchEnvelope(patchText string) bool {
	trimmed := strings.TrimSpace(patchText)
	if strings.HasPrefix(trimmed, "*** Begin Patch") {
		return true
	}
	return strings.Contains(trimmed, "*** ") &&
		(strings.Contains(trimmed, "*** Update File:") ||
			strings.Contains(trimmed, "*** Add File:") ||
			strings.Contains(trimmed, "*** Delete File:"))
}

func buildChangeFilesAndUnifiedDiffs(
	trait ToolTrait,
	inputObj map[string]any,
	rawScalar string,
	rec ReconstructedArtifact,
	defaultRoot string,
	workspaceRoots []string,
) (files []AssimilatedFile, primaryDiff string, totalAdd int, totalDel int) {
	// 1. Freeform multi-file patch (`*** Begin Patch`) — activated when the adapter rule declares
	// `ToolTraitFreeformPatch` or when raw input explicitly carries a `patch`/`input` freeform envelope.
	patchText := rawScalar
	if patchText == "" {
		patchText = firstMapString(inputObj, "patch", "input")
	}
	if patchText != "" && (trait == ToolTraitFreeformPatch || strings.HasPrefix(strings.TrimSpace(patchText), "*** Begin Patch")) && isFreeformPatchEnvelope(patchText) {
		files, primaryDiff, totalAdd, totalDel = parseFreeformPatchFiles(patchText, defaultRoot, workspaceRoots)
		if len(files) > 0 {
			return files, primaryDiff, totalAdd, totalDel
		}
	}

	// 2. Structured `edits[]` array on a single `file_path` / `path`
	targetPath := firstMapString(inputObj, "file_path", "path", "target_file", "filePath", "absolutePath", "notebook_path")
	if targetPath != "" {
		if editsRaw := firstMapSlice(inputObj, "edits"); len(editsRaw) > 0 {
			resolved := normalizeWorkspaceFilePath(targetPath, defaultRoot, workspaceRoots)
			dispRel := displayRelOrBase(resolved, defaultRoot, true)
			var combined strings.Builder
			var fileAdd, fileDel int
			for _, item := range editsRaw {
				em, _ := item.(map[string]any)
				if em == nil {
					continue
				}
				oldS := firstMapString(em, "old_string", "old_str", "oldText", "target")
				newS := firstMapString(em, "new_string", "new_str", "newText", "replacement")
				d, a, del := BuildUnifiedDiff(dispRel, oldS, newS)
				if d != "" {
					combined.WriteString(d)
					fileAdd += a
					fileDel += del
				}
			}
			diffStr := combined.String()
			addCopy, delCopy := fileAdd, fileDel
			files = append(files, AssimilatedFile{
				ID:        "f-1",
				Name:      filepath.Base(resolved),
				Path:      filepath.ToSlash(resolved),
				Diff:      diffStr,
				Kind:      "diff",
				Additions: &addCopy,
				Deletions: &delCopy,
			})
			return files, diffStr, fileAdd, fileDel
		}
	}

	// 3. Reconstructed `rec.Diffs` (ACP v1/v2 native `diff` blocks + single `old_string`/`new_string`/`content`)
	if len(rec.Diffs) > 0 {
		var allDiffs strings.Builder
		for i, td := range rec.Diffs {
			resolved := normalizeWorkspaceFilePath(td.Path, defaultRoot, workspaceRoots)
			dispRel := displayRelOrBase(resolved, defaultRoot, true)
			d, a, del := BuildUnifiedDiff(dispRel, td.OldText, td.NewText)
			addCopy, delCopy := a, del
			totalAdd += a
			totalDel += del
			if d != "" {
				allDiffs.WriteString(d)
			}
			files = append(files, AssimilatedFile{
				ID:        "f-" + strconv.Itoa(i+1),
				Name:      filepath.Base(resolved),
				Path:      filepath.ToSlash(resolved),
				Diff:      d,
				Kind:      "diff",
				Additions: &addCopy,
				Deletions: &delCopy,
			})
		}
		return files, allDiffs.String(), totalAdd, totalDel
	}

	// 4. Locations-only fallback (e.g. while `tool_call` is still streaming arguments)
	for i, loc := range rec.Locations {
		resolved := normalizeWorkspaceFilePath(loc.Path, defaultRoot, workspaceRoots)
		files = append(files, AssimilatedFile{
			ID:   "f-" + strconv.Itoa(i+1),
			Name: filepath.Base(resolved),
			Path: filepath.ToSlash(resolved),
			Kind: "diff",
		})
	}
	return files, "", 0, 0
}

func parseFreeformPatchFiles(patchText, defaultRoot string, workspaceRoots []string) (files []AssimilatedFile, primaryDiff string, totalAdd int, totalDel int) {
	type fileAcc struct {
		rawPath string
		lines   []string
		add     int
		del     int
	}
	var accs []*fileAcc
	var cur *fileAcc

	for _, rawLine := range strings.Split(strings.ReplaceAll(patchText, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(rawLine)
		switch {
		case strings.HasPrefix(trimmed, "*** Update File:"):
			p := strings.TrimSpace(strings.TrimPrefix(trimmed, "*** Update File:"))
			cur = &fileAcc{rawPath: p}
			accs = append(accs, cur)
		case strings.HasPrefix(trimmed, "*** Add File:"):
			p := strings.TrimSpace(strings.TrimPrefix(trimmed, "*** Add File:"))
			cur = &fileAcc{rawPath: p}
			accs = append(accs, cur)
		case strings.HasPrefix(trimmed, "*** Delete File:"):
			p := strings.TrimSpace(strings.TrimPrefix(trimmed, "*** Delete File:"))
			cur = &fileAcc{rawPath: p}
			accs = append(accs, cur)
		case strings.HasPrefix(trimmed, "*** Begin Patch"), strings.HasPrefix(trimmed, "*** End Patch"), strings.HasPrefix(trimmed, "*** Move to:"):
			continue
		default:
			if cur == nil {
				continue
			}
			cur.lines = append(cur.lines, rawLine)
			if strings.HasPrefix(rawLine, "+") && !strings.HasPrefix(rawLine, "+++") {
				cur.add++
			} else if strings.HasPrefix(rawLine, "-") && !strings.HasPrefix(rawLine, "---") {
				cur.del++
			}
		}
	}

	var all strings.Builder
	for i, a := range accs {
		if a.rawPath == "" {
			continue
		}
		resolved := normalizeWorkspaceFilePath(a.rawPath, defaultRoot, workspaceRoots)
		rel := displayRelOrBase(resolved, defaultRoot, true)
		var fb strings.Builder
		fb.WriteString("--- a/" + rel + "\n")
		fb.WriteString("+++ b/" + rel + "\n")
		hasHunk := false
		for _, l := range a.lines {
			if strings.HasPrefix(l, "@@") {
				hasHunk = true
				break
			}
		}
		if !hasHunk {
			fmt.Fprintf(&fb, "@@ -1,%d +1,%d @@\n", max(1, a.del), max(1, a.add))
		}
		for _, l := range a.lines {
			if strings.HasPrefix(l, "@@") && strings.TrimSpace(l) == "@@" {
				fb.WriteString("@@ -1,1 +1,1 @@\n")
			} else {
				fb.WriteString(l + "\n")
			}
		}
		d := fb.String()
		all.WriteString(d)
		addCopy, delCopy := a.add, a.del
		totalAdd += a.add
		totalDel += a.del
		files = append(files, AssimilatedFile{
			ID:        "f-" + strconv.Itoa(i+1),
			Name:      filepath.Base(resolved),
			Path:      filepath.ToSlash(resolved),
			Diff:      d,
			Kind:      "diff",
			Additions: &addCopy,
			Deletions: &delCopy,
		})
	}
	return files, all.String(), totalAdd, totalDel
}

func normalizeWorkspaceFilePath(rawPath, defaultRoot string, workspaceRoots []string) string {
	sanitized := SanitizeIncomingAgentPath(rawPath, defaultRoot, workspaceRoots)
	if safe, err := ResolveSafePath(sanitized, defaultRoot, workspaceRoots); err == nil {
		return safe
	}
	clean := strings.TrimSpace(sanitized)
	if !filepath.IsAbs(clean) && strings.TrimSpace(defaultRoot) != "" {
		return filepath.Clean(filepath.Join(defaultRoot, clean))
	}
	return filepath.Clean(clean)
}

func displayRelOrBase(absOrCleanPath, defaultRoot string, preferRel bool) string {
	if preferRel && strings.TrimSpace(defaultRoot) != "" {
		cleanRoot := filepath.Clean(defaultRoot)
		cleanTarget := filepath.Clean(absOrCleanPath)
		if rel, err := filepath.Rel(cleanRoot, cleanTarget); err == nil && !strings.HasPrefix(rel, "..") && rel != "." {
			return filepath.ToSlash(rel)
		}
		// macOS canonicalization: `defaultRoot` may be `/var/folders/...` or `/tmp/...` while `ResolveSafePath`
		// resolved symlinks to `/private/var/folders/...` or `/private/tmp/...` (or a custom workspace symlink).
		canonRoot := fsutil.CanonicalWorkspacePath(cleanRoot)
		canonTarget := fsutil.CanonicalWorkspacePath(cleanTarget)
		if rel, err := filepath.Rel(canonRoot, canonTarget); err == nil && !strings.HasPrefix(rel, "..") && rel != "." {
			return filepath.ToSlash(rel)
		}
		if resolvedRoot, err := filepath.EvalSymlinks(cleanRoot); err == nil && resolvedRoot != "" {
			if rel, err := filepath.Rel(filepath.Clean(resolvedRoot), cleanTarget); err == nil && !strings.HasPrefix(rel, "..") && rel != "." {
				return filepath.ToSlash(rel)
			}
		}
	}
	return filepath.Base(absOrCleanPath)
}

func looksLikeFilePath(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 320 || strings.ContainsAny(s, "\r\n<>|?*") {
		return false
	}
	if strings.Contains(s, "/") || strings.Contains(s, "\\") {
		return true
	}
	ext := filepath.Ext(s)
	return len(ext) >= 2 && len(ext) <= 10 && !strings.Contains(s, " ")
}
