package harness

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var lineGutterPrefixRe = regexp.MustCompile(`^\s*(?:L?\d+\s*[:|→]\s+|\d+\t)`)

func stripCopiedLineNumberGutters(oldLF, newLF, fileLF string) (string, string, bool) {
	oldLines := strings.Split(oldLF, "\n")
	if len(oldLines) < 2 {
		return oldLF, newLF, false
	}
	matchedLines := 0
	nonEmpty := 0
	for _, l := range oldLines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		nonEmpty++
		if lineGutterPrefixRe.MatchString(l) {
			matchedLines++
		}
	}
	if nonEmpty == 0 || matchedLines < nonEmpty {
		return oldLF, newLF, false
	}
	// Only strip if the file itself doesn't literally contain the first guttered line
	if strings.Contains(fileLF, oldLines[0]) {
		return oldLF, newLF, false
	}
	strippedOld := make([]string, len(oldLines))
	for i, l := range oldLines {
		strippedOld[i] = lineGutterPrefixRe.ReplaceAllString(l, "")
	}
	candidateOld := strings.Join(strippedOld, "\n")

	newLines := strings.Split(newLF, "\n")
	strippedNew := make([]string, len(newLines))
	for i, l := range newLines {
		strippedNew[i] = lineGutterPrefixRe.ReplaceAllString(l, "")
	}
	return candidateOld, strings.Join(strippedNew, "\n"), true
}

var unicodeFoldReplacer = strings.NewReplacer(
	"\u201c", `"`,
	"\u201d", `"`,
	"\u2018", `'`,
	"\u2019", `'`,
	"\u2014", "-",
	"\u2013", "-",
	"\u00a0", " ",
	"\u3000", " ",
)

func foldUnicodeLine(s string) string {
	return strings.TrimRight(unicodeFoldReplacer.Replace(s), " \t")
}

func unescapeDoubleEscapedText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case 'r':
				if i+3 < len(s) && s[i+2] == '\\' && s[i+3] == 'n' {
					b.WriteByte('\n')
					i += 3
					continue
				}
				b.WriteByte('\n')
				i++
				continue
			case 't':
				b.WriteByte('\t')
				i++
				continue
			case '"':
				b.WriteByte('"')
				i++
				continue
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func leadingIndent(s string) string {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return s[:i]
}

func reindentNewLines(fileMatchedLines, oldLines, newLines []string) string {
	// Determine indentation delta from the first non-empty line in fileMatchedLines vs oldLines
	fileIndent := ""
	oldIndent := ""
	foundAnchor := false
	for i := 0; i < len(oldLines) && i < len(fileMatchedLines); i++ {
		if strings.TrimSpace(oldLines[i]) != "" && strings.TrimSpace(fileMatchedLines[i]) != "" {
			fileIndent = leadingIndent(fileMatchedLines[i])
			oldIndent = leadingIndent(oldLines[i])
			foundAnchor = true
			break
		}
	}
	if !foundAnchor || fileIndent == oldIndent {
		return strings.Join(newLines, "\n")
	}
	adjusted := make([]string, len(newLines))
	for i, nl := range newLines {
		if strings.TrimSpace(nl) == "" {
			adjusted[i] = ""
			continue
		}
		if strings.HasPrefix(nl, oldIndent) {
			adjusted[i] = fileIndent + nl[len(oldIndent):]
		} else if oldIndent == "" {
			adjusted[i] = fileIndent + nl
		} else {
			adjusted[i] = nl
		}
	}
	return strings.Join(adjusted, "\n")
}

// applyLineTierMatch locates contiguous line spans `[startLineIdx, startLineIdx+len(oldLines))` in `fileLines`
// where `lineEq(fileLine, oldLine)` holds for every line in the span.
func findLineSpanMatches(fileLines, oldLines []string, lineEq func(a, b string) bool) []int {
	m := len(oldLines)
	if m == 0 || len(fileLines) < m {
		return nil
	}
	var hits []int
	limit := len(fileLines) - m
	for i := 0; i <= limit; i++ {
		ok := true
		for j := 0; j < m; j++ {
			if !lineEq(fileLines[i+j], oldLines[j]) {
				ok = false
				break
			}
		}
		if ok {
			hits = append(hits, i)
		}
	}
	return hits
}

func replaceLineSpans(working string, oldLines, newLines []string, matchStarts []int, preserveIndent bool) string {
	hasTrailingNL := strings.HasSuffix(working, "\n")
	fileLines := strings.Split(working, "\n")
	if hasTrailingNL && len(fileLines) > 0 && fileLines[len(fileLines)-1] == "" {
		fileLines = fileLines[:len(fileLines)-1]
	}

	m := len(oldLines)
	var out []string
	cursor := 0
	for _, start := range matchStarts {
		if start < cursor {
			continue
		}
		out = append(out, fileLines[cursor:start]...)
		if preserveIndent {
			spliced := reindentNewLines(fileLines[start:start+m], oldLines, newLines)
			out = append(out, strings.Split(spliced, "\n")...)
		} else {
			out = append(out, newLines...)
		}
		cursor = start + m
	}
	out = append(out, fileLines[cursor:]...)
	res := strings.Join(out, "\n")
	if hasTrailingNL {
		res += "\n"
	}
	return res
}

func splitLogicalLines(lf string) []string {
	lines := strings.Split(lf, "\n")
	if len(lines) > 1 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// applySingleEditProgressive runs a 5-tier progressive anchor seek for `ed` against `working`:
//   - Gutter pre-normalization: strips copied `12: ` / `12 | ` line-number prefixes when uniform
//   - Tier 1: Exact byte match
//   - Tier 2: Line-level `TrimRight` (trailing spaces/tabs) match
//   - Tier 3: Line-level `TrimSpace` (indentation-insensitive, re-indenting `new_string` to match target indent!)
//   - Tier 4: Unicode smart-quote / dash / NBSP punctuation folding
//   - Tier 5: Weak-model double-escaped literal `\n` / `\t` / `\"` healing
func applySingleEditProgressive(working, absPath string, editIdx int, ed EditOperation) (string, error) {
	oldLF := NormalizeLF([]byte(ed.OldString))
	newLF := NormalizeLF([]byte(ed.NewString))
	if oldLF == "" {
		return "", fmt.Errorf("edit[%d]: old_string must not be empty when editing existing file %s", editIdx, filepath.Base(absPath))
	}

	if sOld, sNew, ok := stripCopiedLineNumberGutters(oldLF, newLF, working); ok {
		oldLF, newLF = sOld, sNew
	}

	// Tier 1: Exact substring match
	if count := strings.Count(working, oldLF); count > 0 {
		if count > 1 && !ed.ReplaceAll {
			return "", fmt.Errorf("edit[%d]: old_string matched %d occurrences in %s; include more surrounding context lines or set replace_all=true", editIdx, count, filepath.Base(absPath))
		}
		if ed.ReplaceAll {
			return strings.ReplaceAll(working, oldLF, newLF), nil
		}
		return strings.Replace(working, oldLF, newLF, 1), nil
	}

	fileLines := splitLogicalLines(working)
	oldLines := splitLogicalLines(oldLF)
	newLines := splitLogicalLines(newLF)

	// Tier 2: Trailing-whitespace tolerant line match
	if hits := findLineSpanMatches(fileLines, oldLines, func(a, b string) bool {
		return strings.TrimRight(a, " \t") == strings.TrimRight(b, " \t")
	}); len(hits) > 0 {
		if len(hits) > 1 && !ed.ReplaceAll {
			return "", fmt.Errorf("edit[%d]: old_string matched %d occurrences (ignoring trailing spaces) in %s; include more context lines", editIdx, len(hits), filepath.Base(absPath))
		}
		if !ed.ReplaceAll {
			hits = hits[:1]
		}
		return replaceLineSpans(working, oldLines, newLines, hits, false), nil
	}

	// Tier 3: Indentation-insensitive `TrimSpace` line match (requires non-empty trimmed anchor!)
	hasNonEmptyLine := false
	for _, l := range oldLines {
		if strings.TrimSpace(l) != "" {
			hasNonEmptyLine = true
			break
		}
	}
	if hasNonEmptyLine {
		if hits := findLineSpanMatches(fileLines, oldLines, func(a, b string) bool {
			return strings.TrimSpace(a) == strings.TrimSpace(b)
		}); len(hits) > 0 {
			if len(hits) > 1 && !ed.ReplaceAll {
				return "", fmt.Errorf("edit[%d]: old_string matched %d indentation-insensitive locations in %s; include more surrounding lines", editIdx, len(hits), filepath.Base(absPath))
			}
			if !ed.ReplaceAll {
				hits = hits[:1]
			}
			return replaceLineSpans(working, oldLines, newLines, hits, true), nil
		}

		// Tier 4: Unicode smart-quote & dash punctuation folding
		if hits := findLineSpanMatches(fileLines, oldLines, func(a, b string) bool {
			return strings.TrimSpace(foldUnicodeLine(a)) == strings.TrimSpace(foldUnicodeLine(b))
		}); len(hits) > 0 {
			if len(hits) > 1 && !ed.ReplaceAll {
				return "", fmt.Errorf("edit[%d]: old_string matched %d locations (after Unicode quote/dash normalization) in %s; include more context", editIdx, len(hits), filepath.Base(absPath))
			}
			if !ed.ReplaceAll {
				hits = hits[:1]
			}
			return replaceLineSpans(working, oldLines, newLines, hits, true), nil
		}
	}

	// Tier 5: Weak-model double-escaped literal `\n` / `\t` / `\"` healing
	if strings.Contains(oldLF, `\n`) && strings.Count(oldLF, `\n`) > strings.Count(oldLF, "\n") {
		healedOld := unescapeDoubleEscapedText(oldLF)
		healedNew := unescapeDoubleEscapedText(newLF)
		if count := strings.Count(working, healedOld); count > 0 {
			if count > 1 && !ed.ReplaceAll {
				return "", fmt.Errorf("edit[%d]: double-escaped old_string matched %d occurrences in %s; include more context", editIdx, count, filepath.Base(absPath))
			}
			if ed.ReplaceAll {
				return strings.ReplaceAll(working, healedOld, healedNew), nil
			}
			return strings.Replace(working, healedOld, healedNew, 1), nil
		}
	}

	// Diagnostics: check if `new_string` is ALREADY present, or show closest matching line window!
	base := filepath.Base(absPath)
	if trimmedNew := strings.TrimSpace(newLF); trimmedNew != "" && strings.Contains(working, trimmedNew) {
		lineNo := lineNumberOfSubstring(working, trimmedNew)
		return "", fmt.Errorf("edit[%d]: old_string not found in %s (note: new_string is ALREADY present at line %d — do NOT repeat an already-applied edit; re-read the file if unsure)", editIdx, base, lineNo)
	}
	hint := closestMatchDiagnostic(fileLines, oldLines)
	return "", fmt.Errorf("edit[%d]: old_string not found in %s.%s", editIdx, base, hint)
}

func lineNumberOfSubstring(text, sub string) int {
	idx := strings.Index(text, sub)
	if idx < 0 {
		return 1
	}
	return 1 + strings.Count(text[:idx], "\n")
}

func closestMatchDiagnostic(fileLines, oldLines []string) string {
	if len(fileLines) == 0 || len(oldLines) == 0 {
		return ""
	}
	// Pick first substantive line in `oldLines` and find the file line sharing the highest token overlap
	anchor := ""
	for _, l := range oldLines {
		t := strings.TrimSpace(l)
		if len(t) >= 4 {
			anchor = strings.ToLower(t)
			break
		}
	}
	if anchor == "" {
		anchor = strings.ToLower(strings.TrimSpace(oldLines[0]))
	}
	if anchor == "" {
		return ""
	}
	tokens := strings.Fields(anchor)
	bestLine := -1
	bestScore := 0
	for idx, fl := range fileLines {
		flLower := strings.ToLower(strings.TrimSpace(fl))
		if flLower == "" {
			continue
		}
		score := 0
		if strings.Contains(flLower, anchor) || strings.Contains(anchor, flLower) {
			score += 4
		}
		for _, tok := range tokens {
			if len(tok) >= 3 && strings.Contains(flLower, tok) {
				score += 2
			}
		}
		if score > bestScore {
			bestScore = score
			bestLine = idx
		}
	}
	if bestLine < 0 || bestScore < 2 {
		return " Call vantaloom_read_file to inspect the exact current lines."
	}
	start := max(0, bestLine-2)
	end := min(len(fileLines), bestLine+min(len(oldLines)+2, 6))
	var b strings.Builder
	fmt.Fprintf(&b, " Closest match near line %d:\n", bestLine+1)
	for i := start; i < end; i++ {
		fmt.Fprintf(&b, "  %d | %s\n", i+1, fileLines[i])
	}
	return strings.TrimRight(b.String(), "\n")
}

// MaybeHealDoubleEscapedNewFile is retained as a no-op for backward signature compatibility;
// `WriteFile` preserves literal escape sequences (such as `\n`) verbatim rather than mutating source files.
func MaybeHealDoubleEscapedNewFile(_ string, content string) string {
	return content
}
