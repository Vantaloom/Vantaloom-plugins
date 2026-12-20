package filehistory

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"time"
)

// replayRows 按 diff 行还原出左右两侧。任何一份合法的 diff 都必须还原得回去：
// ' ' 与 '-' 拼成左侧，' ' 与 '+' 拼成右侧。这是本文件里最重要的不变量——
// 算法可以不最优，但绝不能撒谎。
func replayRows(rows []DiffLine) ([]string, []string) {
	left := []string{}
	right := []string{}
	for _, row := range rows {
		switch row.Op {
		case ' ':
			left = append(left, row.Line)
			right = append(right, row.Line)
		case '-':
			left = append(left, row.Line)
		case '+':
			right = append(right, row.Line)
		}
	}
	return left, right
}

func countRows(rows []DiffLine) (additions int, deletions int) {
	for _, row := range rows {
		switch row.Op {
		case '+':
			additions++
		case '-':
			deletions++
		}
	}
	return additions, deletions
}

func assertRoundTrip(t *testing.T, label string, left []string, right []string, rows []DiffLine) {
	t.Helper()
	gotLeft, gotRight := replayRows(rows)
	if strings.Join(gotLeft, "\x00") != strings.Join(left, "\x00") {
		t.Fatalf("%s: replaying ' ' and '-' rows did not reproduce the left side (%d rows vs %d lines)",
			label, len(gotLeft), len(left))
	}
	if strings.Join(gotRight, "\x00") != strings.Join(right, "\x00") {
		t.Fatalf("%s: replaying ' ' and '+' rows did not reproduce the right side (%d rows vs %d lines)",
			label, len(gotRight), len(right))
	}
}

func bruteForceLCS(left []string, right []string) int {
	table := make([][]int, len(left)+1)
	for index := range table {
		table[index] = make([]int, len(right)+1)
	}
	for i := 1; i <= len(left); i++ {
		for j := 1; j <= len(right); j++ {
			switch {
			case left[i-1] == right[j-1]:
				table[i][j] = table[i-1][j-1] + 1
			case table[i-1][j] > table[i][j-1]:
				table[i][j] = table[i-1][j]
			default:
				table[i][j] = table[i][j-1]
			}
		}
	}
	return table[len(left)][len(right)]
}

func numberedLines(count int, prefix string) []string {
	lines := make([]string, count)
	for index := range lines {
		lines[index] = prefix + strconv.Itoa(index) + " = compute(" + strconv.Itoa(index*7%13) + ");"
	}
	return lines
}

// 这是用户报的那条：853 行的文件只改了一行，事件里却是 +853 -853。
// 旧实现在 n*m > 250000（≈500×500）时整份放弃，退化成「全删+全加」。
func TestLineDiffDoesNotRewriteWholeLargeFile(t *testing.T) {
	for _, size := range []int{400, 501, 853, 2000} {
		left := numberedLines(size, "int value")
		right := append([]string{}, left...)
		right[size/2] = "int valueX = compute(999);"

		rows := LineDiff(left, right)
		additions, deletions := countRows(rows)
		if additions != 1 || deletions != 1 {
			t.Fatalf("%d-line file with a single changed line: got +%d -%d, want +1 -1", size, additions, deletions)
		}
		assertRoundTrip(t, fmt.Sprintf("size=%d", size), left, right, rows)
	}
}

func TestLineDiffPureInsertIntoLargeFile(t *testing.T) {
	left := numberedLines(1200, "row")
	right := append([]string{}, left[:600]...)
	right = append(right, "// inserted", "// inserted too")
	right = append(right, left[600:]...)

	rows := LineDiff(left, right)
	additions, deletions := countRows(rows)
	if additions != 2 || deletions != 0 {
		t.Fatalf("two inserted lines in a 1200-line file: got +%d -%d, want +2 -0", additions, deletions)
	}
	assertRoundTrip(t, "pure insert", left, right, rows)
}

// 中间块超过 dpCellBudget，走 patience 锚点那条路。
func TestLineDiffFallsBackToPatienceAnchors(t *testing.T) {
	const size = 1600 // 1600*1600 = 2_560_000 > dpCellBudget
	left := numberedLines(size, "unique")
	right := append([]string{}, left...)
	changed := 0
	touch := func(index int, text string) {
		right[index] = text
		changed++
	}
	// 首尾都改掉，剥公共行救不了；中间再散着改一批。
	touch(0, "// head rewritten")
	touch(size-1, "// tail rewritten")
	for index := 100; index < size-100; index += 50 {
		touch(index, "// touched "+strconv.Itoa(index))
	}

	rows := LineDiff(left, right)
	assertRoundTrip(t, "patience", left, right, rows)
	additions, deletions := countRows(rows)
	if additions != changed || deletions != changed {
		t.Fatalf("patience path: got +%d -%d, want +%d -%d", additions, deletions, changed, changed)
	}
	if additions >= size {
		t.Fatalf("patience path degraded into a whole-file rewrite: +%d on a %d-line file", additions, size)
	}
}

// 既超预算、又一个唯一公共行都没有：这时「整块换掉」就是正确答案。
func TestLineDiffDegradesOnlyWhenTrulyRewritten(t *testing.T) {
	const size = 1600
	left := make([]string, size)
	right := make([]string, size)
	for index := range left {
		left[index] = "same"
		right[index] = "other"
	}

	rows := LineDiff(left, right)
	assertRoundTrip(t, "degraded", left, right, rows)
	additions, deletions := countRows(rows)
	if additions != size || deletions != size {
		t.Fatalf("fully rewritten file: got +%d -%d, want +%d -%d", additions, deletions, size, size)
	}
}

func TestLineDiffEdgeCases(t *testing.T) {
	cases := []struct {
		name  string
		left  []string
		right []string
	}{
		{"both empty", nil, nil},
		{"empty to content", nil, []string{"a", "b"}},
		{"content to empty", []string{"a", "b"}, nil},
		{"identical", []string{"a", "b", "c"}, []string{"a", "b", "c"}},
		{"single swap", []string{"a"}, []string{"b"}},
		{"prefix only", []string{"a", "b"}, []string{"a"}},
		{"suffix only", []string{"a", "b"}, []string{"b"}},
		{"repeated lines", []string{"x", "x", "x"}, []string{"x", "x"}},
	}
	for _, current := range cases {
		rows := LineDiff(current.left, current.right)
		assertRoundTrip(t, current.name, current.left, current.right, rows)
	}
}

// 随机对拍：还原性必须永远成立；在精确 LCS 预算内还要求最优（公共行数 == LCS）。
func TestLineDiffRandomizedIsValidAndOptimal(t *testing.T) {
	random := rand.New(rand.NewSource(20260827))
	alphabet := []string{"a", "b", "c", "d", "e", "f"}
	for iteration := 0; iteration < 4000; iteration++ {
		makeSide := func() []string {
			length := random.Intn(14)
			side := make([]string, length)
			for index := range side {
				side[index] = alphabet[random.Intn(len(alphabet))]
			}
			return side
		}
		left := makeSide()
		right := makeSide()

		rows := LineDiff(left, right)
		assertRoundTrip(t, fmt.Sprintf("iteration=%d left=%v right=%v", iteration, left, right), left, right, rows)

		common := 0
		for _, row := range rows {
			if row.Op == ' ' {
				common++
			}
		}
		if want := bruteForceLCS(left, right); common != want {
			t.Fatalf("iteration=%d left=%v right=%v: common lines %d, optimal LCS %d", iteration, left, right, common, want)
		}
	}
}

func TestLongestIncreasingByRight(t *testing.T) {
	candidates := [][2]int{{0, 5}, {1, 1}, {2, 6}, {3, 2}, {4, 3}, {5, 7}}
	got := longestIncreasingByRight(candidates)
	if len(got) != 4 {
		t.Fatalf("LIS length = %d, want 4 (got %v)", len(got), got)
	}
	for index := 1; index < len(got); index++ {
		if got[index][0] <= got[index-1][0] || got[index][1] <= got[index-1][1] {
			t.Fatalf("LIS is not strictly increasing on both axes: %v", got)
		}
	}
}

// 大文件的小改动必须是「快」而不只是「对」：旧实现在这个尺寸上会分配一张
// 5000×5000 的 [][]int 表（如果不是先放弃的话）。
func TestLineDiffLargeFileIsFast(t *testing.T) {
	left := numberedLines(20000, "line")
	right := append([]string{}, left...)
	right[19999] = "// changed the very last line"

	started := time.Now()
	rows := LineDiff(left, right)
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("20k-line file with one changed line took %s", elapsed)
	}
	additions, deletions := countRows(rows)
	if additions != 1 || deletions != 1 {
		t.Fatalf("got +%d -%d, want +1 -1", additions, deletions)
	}
}
