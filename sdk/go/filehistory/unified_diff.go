package filehistory

import (
	"fmt"
	"strings"
)

const (
	// maxDiffRows 是一份 diff 正文最多写出的行数；整文件放得下就整文件单 hunk。
	maxDiffRows = 420
	// diffContextLines 是 hunk 模式下每处改动前后保留的上下文行数（同 git 默认）。
	diffContextLines = 3
	// BinaryDiffPlaceholder 是二进制内容的 diff 正文（不把字节硬转成文本）。
	BinaryDiffPlaceholder = "Binary file (diff not shown)"
	// diffTruncatedMarker 是超出行数预算时的截断标记行。
	diffTruncatedMarker = " ... diff truncated ...\n"
)

// UnifiedDiff 生成 before → after 的 unified diff（界面 / 账本用的那一份），返回正文与
// 增删行数。name 写进 `--- a/<name>` / `+++ b/<name>` 头。不存在的一侧传 nil。
//
//   - 任一侧像二进制（IsBinary）：正文是 BinaryDiffPlaceholder，增删记 0。
//   - 行按 \n 切（\r\n 先归一成 \n，末尾换行不算一行）。
//   - 整份 diff 不超过 420 行：整文件单 hunk `@@ -1,N +1,M @@`、上下文一行不落（diff
//     标签页的折叠 / 展开靠这些上下文行）。
//   - 超过：切成上下文 3 行的标准 hunk（改动间隔 ≤ 6 行并进同一个 hunk），正文总共
//     最多 420 行，超出处写 " ... diff truncated ..."。增删行数始终是全量的。
func UnifiedDiff(name string, before []byte, after []byte) (string, int, int) {
	if IsBinary(before) || IsBinary(after) {
		return BinaryDiffPlaceholder, 0, 0
	}
	beforeLines := bytesToLines(before)
	afterLines := bytesToLines(after)
	rows := LineDiff(beforeLines, afterLines)
	additions := 0
	deletions := 0
	for _, row := range rows {
		switch row.Op {
		case '+':
			additions++
		case '-':
			deletions++
		}
	}

	builder := strings.Builder{}
	builder.WriteString("--- a/" + name + "\n")
	builder.WriteString("+++ b/" + name + "\n")

	if len(rows) <= maxDiffRows {
		builder.WriteString(fmt.Sprintf("@@ -1,%d +1,%d @@\n", len(beforeLines), len(afterLines)))
		for _, row := range rows {
			builder.WriteByte(row.Op)
			builder.WriteString(row.Line)
			builder.WriteByte('\n')
		}
		return strings.TrimRight(builder.String(), "\n"), additions, deletions
	}

	// 整文件放不下就退成真正的 hunk。旧版这里曾经「按行截断到 420」，而上下文行排在
	// 改动前面 ⇒ 改动落在文件靠后位置时会被整段裁掉，用户和模型看到一份「什么都没改」的 diff。
	builder.WriteString(buildDiffHunks(rows))
	return strings.TrimRight(builder.String(), "\n"), additions, deletions
}

// CondenseDiffForModel 把「整文件单 hunk、上下文一行不落」的 diff 压成只带 3 行上下文
// 的 hunk（回给模型的那一份）。
//
// 界面要靠完整上下文才折叠得起来、展开得开，所以落进事件、账本的那一份必须保持原样；
// 模型刚亲手写完这个文件，多出来的几百行上下文帮不上忙，却要真金白银的 token。只做文本
// 变换、不重算 diff。已经是 hunk 模式（大文件）或压根不是 diff（二进制占位、错误文案）的
// 原样返回。
func CondenseDiffForModel(diff string) string {
	if diff == "" {
		return diff
	}
	lines := strings.Split(diff, "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "--- ") || !strings.HasPrefix(lines[1], "+++ ") {
		return diff
	}
	// 整文件模式恒为 `@@ -1,N +1,M @@` 这一个头；正文行一律带 ' '/'+'/'-' 前缀，
	// 所以行首的 "@@ -" 只可能是 hunk 头，不会撞上文件里长得像 hunk 头的内容行。
	if !strings.HasPrefix(lines[2], "@@ -1,") {
		return diff
	}
	for _, line := range lines[3:] {
		if strings.HasPrefix(line, "@@ -") {
			return diff // 已经是多 hunk，不用再压。
		}
	}

	rows := make([]DiffLine, 0, len(lines)-3)
	for _, line := range lines[3:] {
		// 空行不该出现（正文行至少有一个前缀字符）。真出现了就整份原样返回——少认
		// 一行会让后面所有 hunk 的行号整体错位，比不压缩糟得多。
		if line == "" {
			return diff
		}
		op := line[0]
		if op != ' ' && op != '+' && op != '-' {
			return diff // 出现了预期之外的行（截断标记之类），别自作主张。
		}
		rows = append(rows, DiffLine{Op: op, Line: line[1:]})
	}

	hunks := buildDiffHunks(rows)
	if hunks == "" {
		return diff
	}
	return strings.TrimRight(lines[0]+"\n"+lines[1]+"\n"+hunks, "\n")
}

// buildDiffHunks 把行序列切成标准 unified hunk。两处改动之间的公共行不超过
// 2*context 时并进同一个 hunk（否则会切出两个只隔一两行的 hunk）。
func buildDiffHunks(rows []DiffLine) string {
	changed := make([]int, 0, 64)
	for index, row := range rows {
		if row.Op == '+' || row.Op == '-' {
			changed = append(changed, index)
		}
	}
	if len(changed) == 0 {
		return ""
	}

	type span struct{ from, to int } // 半开区间，行下标
	spans := make([]span, 0, len(changed))
	for _, index := range changed {
		from := index - diffContextLines
		if from < 0 {
			from = 0
		}
		to := index + diffContextLines + 1
		if to > len(rows) {
			to = len(rows)
		}
		if last := len(spans) - 1; last >= 0 && from <= spans[last].to {
			if to > spans[last].to {
				spans[last].to = to
			}
			continue
		}
		spans = append(spans, span{from: from, to: to})
	}

	// 每行的新旧行号（' ' 两侧都占，'-' 只占旧，'+' 只占新）。
	oldNumbers := make([]int, len(rows))
	newNumbers := make([]int, len(rows))
	oldCursor, newCursor := 1, 1
	for index, row := range rows {
		oldNumbers[index] = oldCursor
		newNumbers[index] = newCursor
		switch row.Op {
		case '+':
			newCursor++
		case '-':
			oldCursor++
		default:
			oldCursor++
			newCursor++
		}
	}

	builder := strings.Builder{}
	emitted := 0
	for _, current := range spans {
		if emitted >= maxDiffRows {
			builder.WriteString(diffTruncatedMarker)
			break
		}
		// 单个 hunk 就撑爆预算时切短它，而不是整段丢掉。hunk 头里的行数按实际写出去的
		// 行算，免得头和正文对不上。
		to := current.to
		if to-current.from > maxDiffRows-emitted {
			to = current.from + (maxDiffRows - emitted)
		}
		oldCount, newCount := 0, 0
		for index := current.from; index < to; index++ {
			switch rows[index].Op {
			case '+':
				newCount++
			case '-':
				oldCount++
			default:
				oldCount++
				newCount++
			}
		}
		builder.WriteString(fmt.Sprintf("@@ -%d,%d +%d,%d @@\n",
			oldNumbers[current.from], oldCount, newNumbers[current.from], newCount))
		for index := current.from; index < to; index++ {
			builder.WriteByte(rows[index].Op)
			builder.WriteString(rows[index].Line)
			builder.WriteByte('\n')
			emitted++
		}
		if to < current.to {
			builder.WriteString(diffTruncatedMarker)
			break
		}
	}
	return builder.String()
}

// bytesToLines 把内容切成行：\r\n → \n，末尾换行不算一行，空内容是零行。
func bytesToLines(data []byte) []string {
	if len(data) == 0 {
		return []string{}
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}
