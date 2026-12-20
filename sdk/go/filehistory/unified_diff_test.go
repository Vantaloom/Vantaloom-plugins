package filehistory

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// ── unifiedDiff 的输出形态 ──────────────────────────────────────────────

func joinLines(lines []string) []byte {
	return []byte(strings.Join(lines, "\n") + "\n")
}

var hunkHeaderPattern = regexp.MustCompile(`(?m)^@@ -(\d+),(\d+) \+(\d+),(\d+) @@$`)

// 小文件继续走「整文件单 hunk、上下文一行不落」——diff 标签页的折叠展开依赖它。
func TestUnifiedDiffKeepsWholeFileContextWhenItFits(t *testing.T) {
	left := numberedLines(50, "x")
	right := append([]string{}, left...)
	right[10] = "// touched"

	diff, additions, deletions := UnifiedDiff("a.go", joinLines(left), joinLines(right))
	if additions != 1 || deletions != 1 {
		t.Fatalf("got +%d -%d, want +1 -1", additions, deletions)
	}
	headers := hunkHeaderPattern.FindAllStringSubmatch(diff, -1)
	if len(headers) != 1 {
		t.Fatalf("small file should stay a single whole-file hunk, got %d hunks", len(headers))
	}
	if headers[0][1] != "1" || headers[0][2] != "50" || headers[0][3] != "1" || headers[0][4] != "50" {
		t.Fatalf("unexpected hunk header %q", headers[0][0])
	}
	if strings.Contains(diff, "diff truncated") {
		t.Fatalf("small file diff should not be truncated:\n%s", diff)
	}
}

// 这是第二个坑：改动落在文件靠后位置时，旧实现按行截断到 420 行，而上下文行
// 排在改动前面 ⇒ 正文里一条改动行都不剩。
func TestUnifiedDiffKeepsLateChangesVisible(t *testing.T) {
	left := numberedLines(900, "x")
	right := append([]string{}, left...)
	right[850] = "// touched near the end"

	diff, additions, deletions := UnifiedDiff("a.go", joinLines(left), joinLines(right))
	if additions != 1 || deletions != 1 {
		t.Fatalf("got +%d -%d, want +1 -1", additions, deletions)
	}
	if !strings.Contains(diff, "+// touched near the end") {
		t.Fatalf("the changed line is missing from the diff body:\n%s", diff)
	}
	if !strings.Contains(diff, "-"+left[850]) {
		t.Fatalf("the removed line is missing from the diff body:\n%s", diff)
	}
	headers := hunkHeaderPattern.FindAllStringSubmatch(diff, -1)
	if len(headers) != 1 {
		t.Fatalf("expected exactly one hunk, got %d", len(headers))
	}
	// 改动在第 851 行（1-based），上下文 3 行 ⇒ hunk 从 848 起、7 行。
	if headers[0][1] != "848" || headers[0][2] != "7" || headers[0][3] != "848" || headers[0][4] != "7" {
		t.Fatalf("unexpected hunk header %q", headers[0][0])
	}
	if lines := strings.Count(diff, "\n") + 1; lines > 20 {
		t.Fatalf("a one-line edit produced a %d-line diff:\n%s", lines, diff)
	}
}

func TestUnifiedDiffSplitsDistantChangesIntoSeparateHunks(t *testing.T) {
	left := numberedLines(900, "x")
	right := append([]string{}, left...)
	right[100] = "// first"
	right[800] = "// second"

	diff, additions, deletions := UnifiedDiff("a.go", joinLines(left), joinLines(right))
	if additions != 2 || deletions != 2 {
		t.Fatalf("got +%d -%d, want +2 -2", additions, deletions)
	}
	headers := hunkHeaderPattern.FindAllStringSubmatch(diff, -1)
	if len(headers) != 2 {
		t.Fatalf("expected 2 hunks, got %d:\n%s", len(headers), diff)
	}
	if headers[0][1] != "98" || headers[1][1] != "798" {
		t.Fatalf("unexpected hunk starts %q / %q", headers[0][0], headers[1][0])
	}
}

// hunk 里的行号必须真的对得上：前端两个 diff 解析器都靠 @@ 头恢复行号。
func TestUnifiedDiffHunkLineNumbersAreConsistent(t *testing.T) {
	left := numberedLines(900, "x")
	right := append([]string{}, left[:300]...)
	right = append(right, "// inserted a", "// inserted b")
	right = append(right, left[300:700]...)
	right = append(right, left[705:]...)

	diff, _, _ := UnifiedDiff("a.go", joinLines(left), joinLines(right))

	var oldNo, newNo int
	inHunk := false
	for _, raw := range strings.Split(diff, "\n") {
		if match := hunkHeaderPattern.FindStringSubmatch(raw); match != nil {
			oldNo, _ = strconv.Atoi(match[1])
			newNo, _ = strconv.Atoi(match[3])
			inHunk = true
			continue
		}
		if !inHunk || raw == "" || strings.HasPrefix(raw, "---") || strings.HasPrefix(raw, "+++") {
			continue
		}
		if strings.HasPrefix(raw, " ... diff truncated") {
			break
		}
		text := raw[1:]
		switch raw[0] {
		case ' ':
			if left[oldNo-1] != text || right[newNo-1] != text {
				t.Fatalf("context line %q does not sit at old:%d/new:%d", text, oldNo, newNo)
			}
			oldNo++
			newNo++
		case '-':
			if left[oldNo-1] != text {
				t.Fatalf("deleted line %q does not sit at old:%d (found %q)", text, oldNo, left[oldNo-1])
			}
			oldNo++
		case '+':
			if right[newNo-1] != text {
				t.Fatalf("added line %q does not sit at new:%d (found %q)", text, newNo, right[newNo-1])
			}
			newNo++
		}
	}
}

func TestUnifiedDiffCountsEveryChangeEvenWhenTruncated(t *testing.T) {
	left := numberedLines(4000, "x")
	right := append([]string{}, left...)
	for index := 0; index < 4000; index += 10 {
		right[index] = "// touched " + strconv.Itoa(index)
	}

	diff, additions, deletions := UnifiedDiff("a.go", joinLines(left), joinLines(right))
	if additions != 400 || deletions != 400 {
		t.Fatalf("got +%d -%d, want +400 -400", additions, deletions)
	}
	if !strings.Contains(diff, "diff truncated") {
		t.Fatalf("400 scattered changes should overflow the row budget and be marked truncated")
	}
	body := strings.Count(diff, "\n") + 1
	if body > maxDiffRows+len(hunkHeaderPattern.FindAllString(diff, -1))+8 {
		t.Fatalf("truncated diff is still %d lines long", body)
	}
}

func TestUnifiedDiffBinaryPlaceholder(t *testing.T) {
	diff, additions, deletions := UnifiedDiff("blob.bin", []byte{0x00, 0x01, 0x02}, []byte{0x00, 0x03})
	if diff != "Binary file (diff not shown)" || additions != 0 || deletions != 0 {
		t.Fatalf("binary diff = %q +%d -%d", diff, additions, deletions)
	}
}

// ── 界面 diff 与模型 diff 的分家 ──────────────────────────────────────────

// 落进事件/账本的那份保持完整上下文（diff 标签页要靠它折叠展开），回给模型的
// 那份压成 hunk。
func TestCondenseDiffForModelShrinksWholeFileContext(t *testing.T) {
	left := numberedLines(400, "x")
	right := append([]string{}, left...)
	right[200] = "// touched"

	display, additions, deletions := UnifiedDiff("a.go", joinLines(left), joinLines(right))
	if additions != 1 || deletions != 1 {
		t.Fatalf("got +%d -%d, want +1 -1", additions, deletions)
	}
	if displayLines := strings.Count(display, "\n") + 1; displayLines < 400 {
		t.Fatalf("display diff should still carry the whole file, got %d lines", displayLines)
	}

	model := CondenseDiffForModel(display)
	modelLines := strings.Count(model, "\n") + 1
	if modelLines > 12 {
		t.Fatalf("model diff should be a small hunk, got %d lines:\n%s", modelLines, model)
	}
	if !strings.Contains(model, "+// touched") || !strings.Contains(model, "-"+left[200]) {
		t.Fatalf("model diff lost the change:\n%s", model)
	}
	headers := hunkHeaderPattern.FindAllStringSubmatch(model, -1)
	if len(headers) != 1 || headers[0][1] != "198" {
		t.Fatalf("unexpected hunk header in model diff: %v", headers)
	}
	if !strings.HasPrefix(model, "--- a/a.go\n+++ b/a.go\n@@ ") {
		t.Fatalf("model diff lost its file headers:\n%s", model)
	}
}

// 已经是 hunk 模式（大文件）的原样返回，不重复加工。
func TestCondenseDiffForModelPassesThroughHunkMode(t *testing.T) {
	left := numberedLines(900, "x")
	right := append([]string{}, left...)
	right[100] = "// first"
	right[800] = "// second"

	display, _, _ := UnifiedDiff("a.go", joinLines(left), joinLines(right))
	if got := CondenseDiffForModel(display); got != display {
		t.Fatalf("hunk-mode diff should pass through unchanged")
	}
}

// 不是 diff 的（二进制占位、错误文案）一律原样返回。
func TestCondenseDiffForModelLeavesNonDiffAlone(t *testing.T) {
	for _, input := range []string{
		"",
		"Binary file (diff not shown)",
		"编辑失败: 找不到匹配的内容",
		"--- a/x\n+++ b/x\n（内容无变化）",
	} {
		if got := CondenseDiffForModel(input); got != input {
			t.Fatalf("CondenseDiffForModel(%q) = %q, want it untouched", input, got)
		}
	}
}

// 压缩后的行号必须仍然对得上原文件——错位比不压缩糟得多。
func TestCondenseDiffForModelKeepsLineNumbers(t *testing.T) {
	left := numberedLines(300, "x")
	right := append([]string{}, left[:50]...)
	right = append(right, "// inserted")
	right = append(right, left[50:120]...)
	right = append(right, left[125:]...)
	right[200] = "// tail touched"

	display, _, _ := UnifiedDiff("a.go", joinLines(left), joinLines(right))
	model := CondenseDiffForModel(display)

	var oldNo, newNo int
	inHunk := false
	for _, raw := range strings.Split(model, "\n") {
		if match := hunkHeaderPattern.FindStringSubmatch(raw); match != nil {
			oldNo, _ = strconv.Atoi(match[1])
			newNo, _ = strconv.Atoi(match[3])
			inHunk = true
			continue
		}
		if !inHunk || strings.HasPrefix(raw, "---") || strings.HasPrefix(raw, "+++") {
			continue
		}
		text := raw[1:]
		switch raw[0] {
		case ' ':
			if left[oldNo-1] != text || right[newNo-1] != text {
				t.Fatalf("context %q not at old:%d/new:%d", text, oldNo, newNo)
			}
			oldNo++
			newNo++
		case '-':
			if left[oldNo-1] != text {
				t.Fatalf("deletion %q not at old:%d (found %q)", text, oldNo, left[oldNo-1])
			}
			oldNo++
		case '+':
			if right[newNo-1] != text {
				t.Fatalf("addition %q not at new:%d (found %q)", text, newNo, right[newNo-1])
			}
			newNo++
		}
	}
	if !inHunk {
		t.Fatalf("condensed diff had no hunk at all:\n%s", model)
	}
}

// 文件本身含有长得像 hunk 头的行时不能被误判成「已经是多 hunk」。
func TestCondenseDiffForModelHandlesHunkLookalikeContent(t *testing.T) {
	left := numberedLines(200, "x")
	left[10] = "@@ -1,2 +3,4 @@ this line lives inside the file"
	right := append([]string{}, left...)
	right[150] = "// touched"

	display, _, _ := UnifiedDiff("a.go", joinLines(left), joinLines(right))
	model := CondenseDiffForModel(display)
	if strings.Count(model, "\n")+1 > 12 {
		t.Fatalf("lookalike content blocked condensation:\n%s", model)
	}
	if !strings.Contains(model, "+// touched") {
		t.Fatalf("condensed diff lost the change:\n%s", model)
	}
}

// 不存在的一侧传 nil：新建 / 删除就是全加 / 全删；\r\n 与 \n 不算改动；末尾换行不算一行。
func TestUnifiedDiffMissingSidesAndLineEndings(t *testing.T) {
	diff, additions, deletions := UnifiedDiff("new.txt", nil, []byte("a\nb\n"))
	if additions != 2 || deletions != 0 || diff != "--- a/new.txt\n+++ b/new.txt\n@@ -1,0 +1,2 @@\n+a\n+b" {
		t.Fatalf("created file diff = %q +%d -%d", diff, additions, deletions)
	}
	_, additions, deletions = UnifiedDiff("gone.txt", []byte("a\nb"), nil)
	if additions != 0 || deletions != 2 {
		t.Fatalf("deleted file: +%d -%d", additions, deletions)
	}
	_, additions, deletions = UnifiedDiff("crlf.txt", []byte("a\r\nb\r\n"), []byte("a\nb"))
	if additions != 0 || deletions != 0 {
		t.Fatalf("line-ending-only change must diff clean: +%d -%d", additions, deletions)
	}
}
