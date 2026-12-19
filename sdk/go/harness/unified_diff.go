package harness

import (
	"fmt"
	"path/filepath"
	"strings"
)

// BuildUnifiedDiff produces a genuine, git-compatible unified diff (`--- a/...`, `+++ b/...`, `@@ ... @@`)
// and exact changed line counts (`+additions`, `-deletions`) instead of counting whole-file lengths.
func BuildUnifiedDiff(displayPath, oldText, newText string) (diff string, additions int, deletions int) {
	rel := filepath.ToSlash(strings.TrimSpace(displayPath))
	if rel == "" {
		rel = "file"
	}
	oldLF := strings.ReplaceAll(strings.ReplaceAll(oldText, "\r\n", "\n"), "\r", "\n")
	newLF := strings.ReplaceAll(strings.ReplaceAll(newText, "\r\n", "\n"), "\r", "\n")

	if oldLF == "" && (strings.Contains(newLF, "\n@@ ") || strings.HasPrefix(newLF, "@@ ") || strings.HasPrefix(newLF, "--- ") || strings.Contains(newLF, "*** Begin Patch")) {
		return normalizeExistingPatchToUnified(rel, newLF)
	}

	oldLines := splitContentLines(oldLF)
	newLines := splitContentLines(newLF)

	if len(oldLines) == 0 && len(newLines) == 0 {
		return "", 0, 0
	}

	prefix := 0
	for prefix < len(oldLines) && prefix < len(newLines) && oldLines[prefix] == newLines[prefix] {
		prefix++
	}
	if prefix == len(oldLines) && prefix == len(newLines) {
		return "", 0, 0
	}

	oldEnd := len(oldLines)
	newEnd := len(newLines)
	for oldEnd > prefix && newEnd > prefix && oldLines[oldEnd-1] == newLines[newEnd-1] {
		oldEnd--
		newEnd--
	}

	midOld := oldLines[prefix:oldEnd]
	midNew := newLines[prefix:newEnd]

	type editOp struct {
		kind byte // ' ', '-', '+'
		line string
	}
	var ops []editOp

	if len(midOld)*len(midNew) <= 160_000 {
		m, n := len(midOld), len(midNew)
		dp := make([][]int, m+1)
		for i := range dp {
			dp[i] = make([]int, n+1)
		}
		for i := m - 1; i >= 0; i-- {
			for j := n - 1; j >= 0; j-- {
				if midOld[i] == midNew[j] {
					dp[i][j] = dp[i+1][j+1] + 1
				} else if dp[i+1][j] >= dp[i][j+1] {
					dp[i][j] = dp[i+1][j]
				} else {
					dp[i][j] = dp[i][j+1]
				}
			}
		}
		i, j := 0, 0
		for i < m || j < n {
			switch {
			case i < m && j < n && midOld[i] == midNew[j]:
				ops = append(ops, editOp{' ', midOld[i]})
				i++
				j++
			case j < n && (i == m || dp[i][j+1] >= dp[i+1][j]):
				ops = append(ops, editOp{'+', midNew[j]})
				additions++
				j++
			default:
				ops = append(ops, editOp{'-', midOld[i]})
				deletions++
				i++
			}
		}
	} else {
		for _, l := range midOld {
			ops = append(ops, editOp{'-', l})
			deletions++
		}
		for _, l := range midNew {
			ops = append(ops, editOp{'+', l})
			additions++
		}
	}

	ctxBeforeStart := max(0, prefix-3)
	ctxAfterEndOld := min(len(oldLines), oldEnd+3)
	oldHunkStart := ctxBeforeStart + 1
	newHunkStart := ctxBeforeStart + 1
	if len(oldLines) == 0 {
		oldHunkStart = 0
	}
	if len(newLines) == 0 {
		newHunkStart = 0
	}

	oldHunkLen := (prefix - ctxBeforeStart) + (ctxAfterEndOld - oldEnd)
	newHunkLen := (prefix - ctxBeforeStart) + (ctxAfterEndOld - oldEnd)
	for _, op := range ops {
		if op.kind == ' ' || op.kind == '-' {
			oldHunkLen++
		}
		if op.kind == ' ' || op.kind == '+' {
			newHunkLen++
		}
	}

	var b strings.Builder
	b.WriteString("--- a/" + rel + "\n")
	b.WriteString("+++ b/" + rel + "\n")
	fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", oldHunkStart, oldHunkLen, newHunkStart, newHunkLen)
	for i := ctxBeforeStart; i < prefix; i++ {
		b.WriteByte(' ')
		b.WriteString(oldLines[i])
		b.WriteByte('\n')
	}
	for _, op := range ops {
		b.WriteByte(op.kind)
		b.WriteString(op.line)
		b.WriteByte('\n')
	}
	for i := oldEnd; i < ctxAfterEndOld; i++ {
		b.WriteByte(' ')
		b.WriteString(oldLines[i])
		b.WriteByte('\n')
	}
	return b.String(), additions, deletions
}

func normalizeExistingPatchToUnified(rel, patch string) (string, int, int) {
	if strings.Contains(patch, "*** Begin Patch") {
		_, d, a, del := parseFreeformPatchFiles(patch, "", nil)
		return d, a, del
	}
	var add, del int
	for _, l := range strings.Split(patch, "\n") {
		if strings.HasPrefix(l, "+") && !strings.HasPrefix(l, "+++") {
			add++
		} else if strings.HasPrefix(l, "-") && !strings.HasPrefix(l, "---") {
			del++
		}
	}
	out := patch
	if !strings.HasPrefix(out, "--- ") {
		out = "--- a/" + rel + "\n+++ b/" + rel + "\n" + out
	}
	return out, add, del
}

func splitContentLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return []string{""}
	}
	return strings.Split(s, "\n")
}
