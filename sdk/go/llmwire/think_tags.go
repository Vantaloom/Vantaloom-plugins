package llmwire

import "strings"

var thinkTagPairs = []struct {
	openPrefix string
	closeTag   string
}{
	{openPrefix: "<thinking", closeTag: "</thinking>"},
	{openPrefix: "<thought", closeTag: "</thought>"},
	{openPrefix: "<seed:think", closeTag: "</seed:think>"},
	{openPrefix: "<think", closeTag: "</think>"},
}

// ThinkTagParser splits inline `<think>...</think>`, `<thinking>...</thinking>`, `<thought>...</thought>`,
// or `<seed:think>...</seed:think>` blocks (including attribute variants like `<think type="cot">`) emitted inside
// regular `content` deltas across arbitrary chunk boundaries, while preserving partial CoT on `max_tokens` truncation.
type ThinkTagParser struct {
	state       int // 0 = initial (leading whitespace/tag), 1 = inside <think>, 2 = normal text
	closeTag    string
	buf         strings.Builder
	stripPostNL bool
}

func matchOpenThinkTag(trimmed string) (openLen int, closeTag string, couldMatch bool) {
	lower := strings.ToLower(trimmed)
	for _, pair := range thinkTagPairs {
		p := pair.openPrefix
		if strings.HasPrefix(lower, p) {
			if len(lower) == len(p) {
				// Need at least one more char (`>` or whitespace attribute)
				return 0, "", true
			}
			next := lower[len(p)]
			if next == '>' {
				return len(p) + 1, pair.closeTag, false
			}
			if next == ' ' || next == '\t' || next == '\r' || next == '\n' {
				gt := strings.IndexByte(lower[len(p):], '>')
				if gt < 0 {
					if len(lower) <= 256 {
						return 0, "", true
					}
					continue
				}
				return len(p) + gt + 1, pair.closeTag, false
			}
			continue
		}
		if strings.HasPrefix(p, lower) {
			couldMatch = true
		}
	}
	return 0, "", couldMatch
}

// Feed consumes `delta` and returns `(thinkingDelta, textDelta)`.
func (p *ThinkTagParser) Feed(delta string) (thinkingOut string, textOut string) {
	if delta == "" {
		return "", ""
	}
	p.buf.WriteString(delta)

	var thinkAcc, textAcc strings.Builder

	for p.buf.Len() > 0 {
		cur := p.buf.String()
		switch p.state {
		case 0:
			trimmed := strings.TrimLeft(cur, " \t\r\n")
			if trimmed == "" {
				// Keep buffering whitespace only if a tag hasn't been ruled out; cap at 256 bytes
				if len(cur) > 256 {
					p.state = 2
					p.buf.Reset()
					textAcc.WriteString(cur)
				}
				return thinkAcc.String(), textAcc.String()
			}
			openLen, closeTag, couldMatch := matchOpenThinkTag(trimmed)
			if openLen > 0 {
				p.state = 1
				p.closeTag = closeTag
				rest := trimmed[openLen:]
				if len(rest) > 0 && rest[0] == '\n' {
					rest = rest[1:]
				} else if len(rest) > 1 && rest[0] == '\r' && rest[1] == '\n' {
					rest = rest[2:]
				}
				p.buf.Reset()
				p.buf.WriteString(rest)
				continue
			}
			if couldMatch {
				// Wait for next chunk to disambiguate `<thi` vs `<table`
				return thinkAcc.String(), textAcc.String()
			}
			p.state = 2
			p.buf.Reset()
			textAcc.WriteString(cur)

		case 1:
			lowerCur := strings.ToLower(cur)
			idx := strings.Index(lowerCur, p.closeTag)
			if idx >= 0 {
				if idx > 0 {
					thinkAcc.WriteString(cur[:idx])
				}
				rest := cur[idx+len(p.closeTag):]
				p.state = 2
				p.stripPostNL = true
				p.buf.Reset()
				p.buf.WriteString(rest)
				continue
			}
			// Hold back any suffix of `cur` that could be a prefix of `p.closeTag` (e.g. `</thi`)
			hold := partialSuffixMatchLen(lowerCur, p.closeTag)
			emitLen := len(cur) - hold
			if emitLen > 0 {
				thinkAcc.WriteString(cur[:emitLen])
				p.buf.Reset()
				p.buf.WriteString(cur[emitLen:])
			}
			return thinkAcc.String(), textAcc.String()

		case 2:
			if p.stripPostNL {
				trimmed := strings.TrimLeft(cur, "\r\n")
				if trimmed == "" && len(cur) <= 2 {
					// Wait one chunk in case `\r` is followed by `\n`
					return thinkAcc.String(), textAcc.String()
				}
				p.stripPostNL = false
				cur = trimmed
			}
			p.buf.Reset()
			textAcc.WriteString(cur)
		}
	}

	return thinkAcc.String(), textAcc.String()
}

// Flush drains any buffered bytes at stream end. If the stream truncated inside `<think>` before `</think>`,
// the buffered partial thought is emitted as `thinkingOut` so truncated CoT is never silently lost.
func (p *ThinkTagParser) Flush() (thinkingOut string, textOut string) {
	rem := p.buf.String()
	p.buf.Reset()
	if rem == "" {
		return "", ""
	}
	if p.state == 1 {
		return rem, ""
	}
	if p.stripPostNL {
		rem = strings.TrimLeft(rem, "\r\n")
		p.stripPostNL = false
	}
	return "", rem
}

func partialSuffixMatchLen(s, tag string) int {
	maxK := len(tag) - 1
	if maxK > len(s) {
		maxK = len(s)
	}
	for k := maxK; k >= 1; k-- {
		if s[len(s)-k:] == tag[:k] {
			return k
		}
	}
	return 0
}
