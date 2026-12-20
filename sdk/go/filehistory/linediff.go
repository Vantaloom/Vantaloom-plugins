package filehistory

// 行级 diff。
//
// 旧版最早是一张完整的 O(N·M) LCS DP 表，外加一条守卫：n*m > 250000（≈500×500）就
// 左边全部 '-'、右边全部 '+'。于是任何超过约 500 行的文件哪怕只改一行，也被算成整份
// 重写（2026-08 从真实对话记录里实锤：283 个文件 diff 中 136 个落在这条分支上）。这份
// diff 同时是改动统计、界面要渲染的正文、回给模型的工具结果正文，所以模型每改一次大文件
// 看到的都是「整个文件被删掉」，还要为此付几百行的 token。
//
// 现在的做法，按代价从低到高三级：
//  1. 剥掉首尾公共行。真实编辑几乎总是集中在很小一段，剥完之后中间那块通常只有几行。
//  2. 中间那块小到能塞进 DP 预算就走精确 LCS（与最早的实现同一套回溯规则，输出逐字节不变）。
//  3. 还是太大就用 patience 锚点：两侧都只出现一次的行按最长上升子序列挑成锚点，锚点
//     之间递归。源码里绝大多数行是唯一的，一层锚点就能把几千行的区间切成一堆小块。
//
// 只有「一块既超预算、又一个唯一公共行都没有」的区间才会退化成「全删+全加」——那种
// 输入本来也确实是整块重写。退化范围是这一块，不再是整个文件。

// dpCellBudget 是精确 LCS 允许的表格大小（单元数）。int32 存储 ⇒ 8MB 上限。
const dpCellBudget = 2_000_000

// DiffLine 是行级 diff 的一行：Op 为 ' '（两侧相同）、'-'（只在左侧）、'+'（只在右侧）。
type DiffLine struct {
	Op   byte
	Line string
}

// LineDiff 计算 left → right 的行级 diff。' ' 与 '-' 行按序拼回 left，' ' 与 '+' 行按序
// 拼回 right；精确 LCS 预算之内公共行数最优。
func LineDiff(left []string, right []string) []DiffLine {
	differ := &lineDiffer{leftLines: left, rightLines: right}
	differ.intern()
	differ.rows = make([]DiffLine, 0, len(left)+len(right))
	differ.walk(0, len(left), 0, len(right))
	return differ.rows
}

type lineDiffer struct {
	leftLines  []string
	rightLines []string
	// 行内化成整数：比较从字符串比较降成整数比较，DP 内层循环因此快一个数量级。
	left  []int32
	right []int32
	table []int32
	rows  []DiffLine
}

func (differ *lineDiffer) intern() {
	ids := make(map[string]int32, len(differ.leftLines)+len(differ.rightLines))
	next := int32(0)
	idOf := func(line string) int32 {
		if existing, ok := ids[line]; ok {
			return existing
		}
		next++
		ids[line] = next
		return next
	}
	differ.left = make([]int32, len(differ.leftLines))
	for index, line := range differ.leftLines {
		differ.left[index] = idOf(line)
	}
	differ.right = make([]int32, len(differ.rightLines))
	for index, line := range differ.rightLines {
		differ.right[index] = idOf(line)
	}
}

func (differ *lineDiffer) emit(op byte, line string) {
	differ.rows = append(differ.rows, DiffLine{Op: op, Line: line})
}

func (differ *lineDiffer) emitDeletes(from int, to int) {
	for index := from; index < to; index++ {
		differ.emit('-', differ.leftLines[index])
	}
}

func (differ *lineDiffer) emitInserts(from int, to int) {
	for index := from; index < to; index++ {
		differ.emit('+', differ.rightLines[index])
	}
}

// walk 把 left[leftLo:leftHi] 与 right[rightLo:rightHi] 的差异按顺序追加到 rows。
func (differ *lineDiffer) walk(leftLo int, leftHi int, rightLo int, rightHi int) {
	for leftLo < leftHi && rightLo < rightHi && differ.left[leftLo] == differ.right[rightLo] {
		differ.emit(' ', differ.leftLines[leftLo])
		leftLo++
		rightLo++
	}
	// 尾部公共行要等中间那段输出完才能追加，所以先记数、后补。
	suffix := 0
	for leftHi > leftLo && rightHi > rightLo && differ.left[leftHi-1] == differ.right[rightHi-1] {
		leftHi--
		rightHi--
		suffix++
	}
	differ.middle(leftLo, leftHi, rightLo, rightHi)
	for index := 0; index < suffix; index++ {
		differ.emit(' ', differ.leftLines[leftHi+index])
	}
}

// middle 处理已经剥掉首尾公共行的区间：此时首行与末行两侧必定不同。
func (differ *lineDiffer) middle(leftLo int, leftHi int, rightLo int, rightHi int) {
	rows := leftHi - leftLo
	cols := rightHi - rightLo
	switch {
	case rows <= 0 && cols <= 0:
		return
	case rows <= 0:
		differ.emitInserts(rightLo, rightHi)
		return
	case cols <= 0:
		differ.emitDeletes(leftLo, leftHi)
		return
	}
	if rows*cols <= dpCellBudget {
		differ.exactLCS(leftLo, leftHi, rightLo, rightHi)
		return
	}
	if differ.patience(leftLo, leftHi, rightLo, rightHi) {
		return
	}
	// 既超预算又找不到任何唯一公共行：这一块确实是整块换掉了。
	differ.emitDeletes(leftLo, leftHi)
	differ.emitInserts(rightLo, rightHi)
}

// exactLCS 是最早那张 DP 表，回溯规则一字不改，只把 [][]int 换成一块复用的扁平
// []int32，并去掉每追加一行就前插的 O(n²)。
func (differ *lineDiffer) exactLCS(leftLo int, leftHi int, rightLo int, rightHi int) {
	rows := leftHi - leftLo
	cols := rightHi - rightLo
	stride := cols + 1
	need := (rows + 1) * stride
	if cap(differ.table) < need {
		differ.table = make([]int32, need)
	}
	table := differ.table[:need]
	for index := range table {
		table[index] = 0
	}
	for i := 1; i <= rows; i++ {
		base := i * stride
		prev := base - stride
		leftID := differ.left[leftLo+i-1]
		for j := 1; j <= cols; j++ {
			switch {
			case leftID == differ.right[rightLo+j-1]:
				table[base+j] = table[prev+j-1] + 1
			case table[prev+j] > table[base+j-1]:
				table[base+j] = table[prev+j]
			default:
				table[base+j] = table[base+j-1]
			}
		}
	}
	start := len(differ.rows)
	i, j := rows, cols
	for i > 0 && j > 0 {
		switch {
		case differ.left[leftLo+i-1] == differ.right[rightLo+j-1]:
			differ.emit(' ', differ.leftLines[leftLo+i-1])
			i--
			j--
		case table[(i-1)*stride+j] > table[i*stride+j-1]:
			differ.emit('-', differ.leftLines[leftLo+i-1])
			i--
		default:
			differ.emit('+', differ.rightLines[rightLo+j-1])
			j--
		}
	}
	for ; i > 0; i-- {
		differ.emit('-', differ.leftLines[leftLo+i-1])
	}
	for ; j > 0; j-- {
		differ.emit('+', differ.rightLines[rightLo+j-1])
	}
	// 回溯是从后往前走的，翻回正序。
	tail := differ.rows[start:]
	for head, last := 0, len(tail)-1; head < last; head, last = head+1, last-1 {
		tail[head], tail[last] = tail[last], tail[head]
	}
}

// patience 用「两侧都只出现一次的行」当锚点把区间切小，切成功返回 true。
// 锚点集合取最长上升子序列，保证锚点在两侧的先后顺序一致。
func (differ *lineDiffer) patience(leftLo int, leftHi int, rightLo int, rightHi int) bool {
	anchors := differ.uniqueAnchors(leftLo, leftHi, rightLo, rightHi)
	if len(anchors) == 0 {
		return false
	}
	cursorLeft := leftLo
	cursorRight := rightLo
	for _, anchor := range anchors {
		differ.walk(cursorLeft, anchor[0], cursorRight, anchor[1])
		differ.emit(' ', differ.leftLines[anchor[0]])
		cursorLeft = anchor[0] + 1
		cursorRight = anchor[1] + 1
	}
	differ.walk(cursorLeft, leftHi, cursorRight, rightHi)
	return true
}

// uniqueAnchors 返回按左侧下标递增排列的 (leftIndex, rightIndex) 锚点。
func (differ *lineDiffer) uniqueAnchors(leftLo int, leftHi int, rightLo int, rightHi int) [][2]int {
	countLeft := make(map[int32]int, leftHi-leftLo)
	for index := leftLo; index < leftHi; index++ {
		countLeft[differ.left[index]]++
	}
	countRight := make(map[int32]int, rightHi-rightLo)
	positionRight := make(map[int32]int, rightHi-rightLo)
	for index := rightLo; index < rightHi; index++ {
		id := differ.right[index]
		countRight[id]++
		positionRight[id] = index
	}
	candidates := make([][2]int, 0, 64)
	for index := leftLo; index < leftHi; index++ {
		id := differ.left[index]
		if countLeft[id] != 1 || countRight[id] != 1 {
			continue
		}
		candidates = append(candidates, [2]int{index, positionRight[id]})
	}
	if len(candidates) == 0 {
		return nil
	}
	return longestIncreasingByRight(candidates)
}

// longestIncreasingByRight 在按左侧下标递增的候选里取右侧下标的最长上升子序列
// （patience sorting + 回链）。
func longestIncreasingByRight(candidates [][2]int) [][2]int {
	if len(candidates) == 0 {
		return nil
	}
	tailIndexes := make([]int, 0, len(candidates))
	previous := make([]int, len(candidates))
	for index := range previous {
		previous[index] = -1
	}
	for index, candidate := range candidates {
		lo, hi := 0, len(tailIndexes)
		for lo < hi {
			mid := (lo + hi) / 2
			if candidates[tailIndexes[mid]][1] < candidate[1] {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		if lo > 0 {
			previous[index] = tailIndexes[lo-1]
		}
		if lo == len(tailIndexes) {
			tailIndexes = append(tailIndexes, index)
			continue
		}
		tailIndexes[lo] = index
	}
	result := make([][2]int, len(tailIndexes))
	cursor := tailIndexes[len(tailIndexes)-1]
	for position := len(tailIndexes) - 1; position >= 0; position-- {
		result[position] = candidates[cursor]
		cursor = previous[cursor]
	}
	return result
}
