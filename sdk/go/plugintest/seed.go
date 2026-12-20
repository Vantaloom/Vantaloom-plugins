// Package plugintest provides deterministic `mulberry32` synthetic workload generators
// (bit-exact with frontend `apps/workbench/shared/mock-scale.ts` and `mock-markdown-fuzz.ts`),
// 5-dimensional hardware profilers (CPU, Heap/GC pause, I/O), and Chaos Monkey fault injectors.
package plugintest

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Scale mirrors frontend `MockScale` in `apps/workbench/shared/mock-scale.ts`.
type Scale struct {
	Rounds               int
	Tools                int
	LiveTools            int
	OutputLines          int
	Conversations        int
	Projects             int
	ProjectConversations int
	Files                int
	GitChanges           int
	Commits              int
	Branches             int
	PullRequests         int
	PRFiles              int
	TerminalLines        int
	Unique               int
	Fuzz                 int
}

// Preset returns the exact scale configuration matching frontend light / heavy / extreme presets.
func Preset(name string) Scale {
	switch name {
	case "light":
		return Scale{
			Rounds: 200, Tools: 20, LiveTools: 0, OutputLines: 200,
			Conversations: 500, Projects: 20, ProjectConversations: 50,
			Files: 5_000, GitChanges: 500, Commits: 1_000, Branches: 50,
			PullRequests: 50, PRFiles: 300, TerminalLines: 20_000, Unique: 0, Fuzz: 0,
		}
	case "extreme":
		return Scale{
			Rounds: 5_000, Tools: 100, LiveTools: 3_000, OutputLines: 20_000,
			Conversations: 20_000, Projects: 1_000, ProjectConversations: 200,
			Files: 200_000, GitChanges: 30_000, Commits: 100_000, Branches: 3_000,
			PullRequests: 3_000, PRFiles: 20_000, TerminalLines: 1_000_000, Unique: 1, Fuzz: 0,
		}
	default: // "heavy"
		return Scale{
			Rounds: 2_000, Tools: 50, LiveTools: 400, OutputLines: 2_000,
			Conversations: 5_000, Projects: 200, ProjectConversations: 100,
			Files: 50_000, GitChanges: 5_000, Commits: 20_000, Branches: 500,
			PullRequests: 500, PRFiles: 3_000, TerminalLines: 200_000, Unique: 1, Fuzz: 0,
		}
	}
}

// SeededRandom implements the exact `mulberry32` PRNG used by frontend `seededRandom(seed)` in `mock-scale.ts`,
// producing bit-identical IEEE-754 float64 values in [0, 1) for any uint32 seed.
func SeededRandom(seed uint32) func() float64 {
	state := seed
	return func() float64 {
		state += 0x6d2b79f5
		t := state
		t = (t ^ (t >> 15)) * (t | 1)
		t ^= t + (t^(t>>7))*(t|61)
		return float64(t^(t>>14)) / 4294967296.0
	}
}

// Pick selects an element from list using rng, matching JS `list[Math.floor(random() * list.length)]`.
func Pick[T any](rng func() float64, list []T) T {
	idx := int(math.Floor(rng() * float64(len(list))))
	if idx >= len(list) {
		idx = len(list) - 1
	}
	return list[idx]
}

var (
	StressDirs = []string{
		"apps", "packages", "src", "components", "plugins", "shared", "lib", "server", "internal", "cmd",
		"conversation", "sidebar", "terminal", "git", "files", "trace", "market", "runtime", "store", "api",
		"hooks", "styles", "tests", "fixtures", "docs", "scripts", "workers", "ui", "kernel", "events",
	}
	StressStems = []string{
		"index", "service", "panel", "rows", "model", "store", "events", "parser", "render", "layout",
		"helpers", "types", "client", "server", "worker", "cache", "queue", "stream", "diff", "tree",
		"history", "graph", "window", "measure", "anchor", "cursor", "session", "runtime", "config", "router",
	}
	StressExts = []string{
		".ts", ".tsx", ".go", ".css", ".md", ".json", ".py", ".rs", ".sql", ".yaml",
	}
)

// StressPath produces the exact deterministic synthetic path for index n as `stressPath(n)` in `mock-scale.ts`.
func StressPath(n int) string {
	// Match JS `(n * 2654435761) >>> 0` (exact for n up to 2^53 / 2654435761 ≈ 3.39e6)
	seed := uint32(uint64(n) * 2654435761)
	rng := SeededRandom(seed)
	depth := 2 + int(math.Floor(rng()*5))
	var b strings.Builder
	b.Grow(64)
	for i := 0; i < depth; i++ {
		if i > 0 {
			b.WriteByte('/')
		}
		b.WriteString(Pick(rng, StressDirs))
	}
	b.WriteByte('/')
	b.WriteString(Pick(rng, StressStems))
	b.WriteByte('-')
	b.WriteString(strconv.Itoa(n))
	b.WriteString(Pick(rng, StressExts))
	return b.String()
}

var (
	fuzzZH = []string{
		"对话流", "虚拟列表", "行高", "滚动锚定", "占位", "甩动", "触控板", "急停", "补偿", "视口", "折行", "排版",
		"这一步", "先看", "然后", "改成", "按块渲染", "一帧只换一块", "量出来", "算出来", "不准", "跳一下",
		"侧栏", "会话列表", "文件树", "提交历史", "终端", "轨迹", "工程", "分支", "合并", "回滚",
		"，", "，", "。", "；", "：", "（", "）", "、",
	}
	fuzzEN = []string{
		"the", "row", "height", "is", "computed", "before", "mount", "scroll", "anchor", "viewport", "fling",
		"placeholder", "upgrade", "layout", "measure", "pretext", "canvas", "segment", "line", "break", "width",
		"React", "Chrome", "useLayoutEffect", "ResizeObserver", "requestAnimationFrame", "binary", "search",
	}
	fuzzCodeWords = []string{
		"const", "let", "return", "if", "for", "await", "rows", "offset", "height", "=>", "===", "{", "}", "(", ")", ";", "map", "filter",
	}
	fuzzLangs = []string{"ts", "go", "bash", "", "json", "py"}
)

func randInt(rng func() float64, min, max int) int {
	return min + int(math.Floor(rng()*float64(max-min+1)))
}

func fuzzWords(rng func() float64, count int) string {
	var out strings.Builder
	for i := 0; i < count; i++ {
		r := rng()
		if r < 0.55 {
			out.WriteString(Pick(rng, fuzzZH))
		} else if r < 0.9 {
			cur := out.String()
			if len(cur) > 0 && !strings.HasSuffix(cur, " ") {
				out.WriteByte(' ')
			}
			out.WriteString(Pick(rng, fuzzEN))
			out.WriteByte(' ')
		} else if r < 0.95 {
			fmt.Fprintf(&out, " %d ", randInt(rng, 1, 99999))
		} else {
			fmt.Fprintf(&out, " %s ", StressPath(randInt(rng, 0, 5000)))
		}
	}
	return strings.TrimSpace(out.String())
}

func fuzzInlineLine(rng func() float64) string {
	n := randInt(rng, 1, 6)
	parts := make([]string, 0, n)
	for i := 0; i < n; i++ {
		r := rng()
		text := fuzzWords(rng, randInt(rng, 2, 18))
		switch {
		case r < 0.45:
			parts = append(parts, text)
		case r < 0.60:
			parts = append(parts, "**"+fuzzWords(rng, randInt(rng, 1, 5))+"**")
		case r < 0.68:
			parts = append(parts, "*"+fuzzWords(rng, randInt(rng, 1, 4))+"*")
		case r < 0.85:
			var code string
			if rng() < 0.5 {
				code = StressPath(randInt(rng, 0, 9000))
			} else {
				code = Pick(rng, fuzzCodeWords) + Pick(rng, fuzzEN)
			}
			parts = append(parts, "`"+code+"`")
		case r < 0.92:
			parts = append(parts, "["+fuzzWords(rng, randInt(rng, 1, 4))+"](https://example.com/"+Pick(rng, fuzzEN)+")")
		case r < 0.96:
			parts = append(parts, "https://example.com/"+strings.Repeat("a", randInt(rng, 20, 160)))
		default:
			parts = append(parts, strings.Repeat("x", randInt(rng, 40, 220)))
		}
	}
	sep := ""
	if rng() < 0.5 {
		sep = " "
	}
	return strings.Join(parts, sep)
}

func fuzzParagraph(rng func() float64) string {
	lines := make([]string, randInt(rng, 1, 4))
	for i := range lines {
		lines[i] = fuzzInlineLine(rng)
	}
	return strings.Join(lines, "\n")
}

func fuzzList(rng func() float64, depth int) []string {
	ordered := rng() < 0.4
	maxItems := 8
	if depth > 0 {
		maxItems = 4
	}
	count := randInt(rng, 1, maxItems)
	var lines []string
	for i := 0; i < count; i++ {
		marker := "-"
		if ordered {
			marker = strconv.Itoa(i+1) + "."
		}
		task := ""
		if !ordered && rng() < 0.15 {
			if rng() < 0.5 {
				task = "[x] "
			} else {
				task = "[ ] "
			}
		}
		body := ""
		if rng() >= 0.1 {
			body = fuzzInlineLine(rng)
		}
		lines = append(lines, strings.Repeat("  ", depth)+marker+" "+task+body)
		if depth < 2 && rng() < 0.2 {
			lines = append(lines, fuzzList(rng, depth+1)...)
		}
	}
	return lines
}

func fuzzCodeBlock(rng func() float64) string {
	maxLines := 14
	if rng() < 0.1 {
		maxLines = 60
	}
	n := randInt(rng, 1, maxLines)
	lines := make([]string, 0, n+2)
	lines = append(lines, "```"+Pick(rng, fuzzLangs))
	for i := 0; i < n; i++ {
		indent := strings.Repeat("  ", randInt(rng, 0, 4))
		var width int
		if rng() < 0.15 {
			width = randInt(rng, 30, 90)
		} else {
			width = randInt(rng, 2, 14)
		}
		words := make([]string, width)
		for j := 0; j < width; j++ {
			words[j] = Pick(rng, fuzzCodeWords)
		}
		lines = append(lines, indent+strings.Join(words, " "))
	}
	lines = append(lines, "```")
	return strings.Join(lines, "\n")
}

func fuzzTable(rng func() float64) string {
	cols := randInt(rng, 2, 6)
	rows := randInt(rng, 1, 12)
	formatRow := func(cells []string) string {
		return "| " + strings.Join(cells, " | ") + " |"
	}
	head := make([]string, cols)
	sep := make([]string, cols)
	for c := 0; c < cols; c++ {
		head[c] = fuzzWords(rng, randInt(rng, 1, 3))
		sep[c] = "---"
	}
	out := make([]string, 0, rows+2)
	out = append(out, formatRow(head), formatRow(sep))
	for r := 0; r < rows; r++ {
		cells := make([]string, cols)
		for c := 0; c < cols; c++ {
			if rng() < 0.2 {
				cells[c] = "`" + Pick(rng, fuzzCodeWords) + Pick(rng, fuzzEN) + "`"
			} else {
				maxW := 4
				if rng() < 0.2 {
					maxW = 14
				}
				cells[c] = fuzzWords(rng, randInt(rng, 1, maxW))
			}
		}
		out = append(out, formatRow(cells))
	}
	return strings.Join(out, "\n")
}

func fuzzQuote(rng func() float64, depth int) []string {
	count := randInt(rng, 1, 3)
	var lines []string
	for i := 0; i < count; i++ {
		if i > 0 {
			lines = append(lines, ">")
		}
		r := rng()
		switch {
		case r < 0.6:
			for _, l := range strings.Split(fuzzParagraph(rng), "\n") {
				lines = append(lines, "> "+l)
			}
		case r < 0.8:
			for _, l := range fuzzList(rng, 0) {
				lines = append(lines, "> "+l)
			}
		case depth < 1:
			for _, l := range fuzzQuote(rng, depth+1) {
				lines = append(lines, "> "+l)
			}
		default:
			lines = append(lines, "> "+fuzzInlineLine(rng))
		}
	}
	return lines
}

// FuzzMarkdown mirrors `fuzzMarkdown` in `apps/workbench/plugins/conversation-data/mock-markdown-fuzz.ts`.
func FuzzMarkdown(rng func() float64) string {
	count := 1
	if rng() >= 0.3 {
		maxB := 8
		if rng() < 0.1 {
			maxB = 24
		}
		count = randInt(rng, 2, maxB)
	}
	blocks := make([]string, 0, count)
	for i := 0; i < count; i++ {
		r := rng()
		switch {
		case r < 0.42:
			blocks = append(blocks, fuzzParagraph(rng))
		case r < 0.52:
			blocks = append(blocks, strings.Repeat("#", randInt(rng, 1, 6))+" "+fuzzWords(rng, randInt(rng, 2, 12)))
		case r < 0.66:
			blocks = append(blocks, strings.Join(fuzzList(rng, 0), "\n"))
		case r < 0.75:
			blocks = append(blocks, fuzzCodeBlock(rng))
		case r < 0.84:
			blocks = append(blocks, fuzzTable(rng))
		case r < 0.92:
			blocks = append(blocks, strings.Join(fuzzQuote(rng, 0), "\n"))
		default:
			blocks = append(blocks, "---")
		}
	}
	return strings.Join(blocks, "\n\n")
}

// FuzzUserMessage mirrors `fuzzUserMessage` in `mock-markdown-fuzz.ts`.
func FuzzUserMessage(rng func() float64) string {
	r := rng()
	switch {
	case r < 0.35:
		return fuzzWords(rng, randInt(rng, 1, 12))
	case r < 0.70:
		lines := make([]string, randInt(rng, 2, 8))
		for i := range lines {
			lines[i] = fuzzWords(rng, randInt(rng, 2, 30))
		}
		return strings.Join(lines, "\n")
	case r < 0.85:
		lines := make([]string, randInt(rng, 12, 60))
		for i := range lines {
			lines[i] = fuzzWords(rng, randInt(rng, 1, 24))
		}
		return strings.Join(lines, "\n")
	case r < 0.93:
		return fuzzWords(rng, 4) + " " + strings.Repeat("y", randInt(rng, 80, 400))
	default:
		n := randInt(rng, 1, 4)
		parts := make([]string, n)
		for i := range parts {
			parts[i] = fuzzWords(rng, 3) + "\n\n" + fuzzWords(rng, randInt(rng, 10, 60))
		}
		return strings.Join(parts, "\n")
	}
}
