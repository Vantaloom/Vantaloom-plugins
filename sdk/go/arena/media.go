package arena

import (
	"bytes"
	"encoding/binary"
	"strconv"
	"strings"

	"vantaloom.dev/sdk/go/fsutil"
)

// NormalizeLF converts all "\r\n" and bare "\r" sequences into "\n" and counts resulting lines.
func NormalizeLF(s string) (clean string, lineCount uint32) {
	return fsutil.NormalizeLFWithCount(s)
}

// NormalizeLFBytes normalizes "\r\n" and bare "\r" into "\n" in-place when mutable or returns src untouched if clean.
func NormalizeLFBytes(src []byte) (clean []byte, lineCount uint32) {
	if len(src) == 0 {
		return src, 0
	}
	firstCR := bytes.IndexByte(src, '\r')
	if firstCR < 0 {
		lines := uint32(bytes.Count(src, []byte{'\n'})) + 1
		if src[len(src)-1] == '\n' {
			lines--
		}
		return src, lines
	}

	out := make([]byte, 0, len(src))
	out = append(out, src[:firstCR]...)
	lines := uint32(bytes.Count(src[:firstCR], []byte{'\n'}))

	for i := firstCR; i < len(src); i++ {
		ch := src[i]
		if ch == '\r' {
			if i+1 < len(src) && src[i+1] == '\n' {
				i++
			}
			out = append(out, '\n')
			lines++
		} else {
			out = append(out, ch)
			if ch == '\n' {
				lines++
			}
		}
	}
	if len(out) > 0 && out[len(out)-1] != '\n' {
		lines++
	}
	return out, lines
}

// ImageMeta holds pixel dimensions extracted directly from file headers without pixel decoding (< 1µs).
type ImageMeta struct {
	Width  uint32
	Height uint32
	Format string
}

// SniffImageDimensions extracts exact pixel width & height from PNG, GIF, WebP (VP8/VP8L/VP8X),
// JPEG (skipping EXIF APP1 thumbnails to read true SOFn frame), and SVG headers without bitmap decoding.
func SniffImageDimensions(data []byte) (ImageMeta, bool) {
	// 1. PNG: 8-byte signature + 4-byte len + "IHDR" + uint32 width + uint32 height (24 bytes minimum)
	if len(data) >= 24 &&
		data[0] == 0x89 && data[1] == 'P' && data[2] == 'N' && data[3] == 'G' &&
		data[4] == 0x0D && data[5] == 0x0A && data[6] == 0x1A && data[7] == 0x0A &&
		string(data[12:16]) == "IHDR" {
		w := binary.BigEndian.Uint32(data[16:20])
		h := binary.BigEndian.Uint32(data[20:24])
		if w > 0 && h > 0 {
			return ImageMeta{Width: w, Height: h, Format: "png"}, true
		}
	}

	// 2. GIF: "GIF87a" or "GIF89a" + little-endian uint16 width & height (10 bytes minimum)
	if len(data) >= 10 && data[0] == 'G' && data[1] == 'I' && data[2] == 'F' &&
		data[3] == '8' && (data[4] == '7' || data[4] == '9') && data[5] == 'a' {
		w := uint32(binary.LittleEndian.Uint16(data[6:8]))
		h := uint32(binary.LittleEndian.Uint16(data[8:10]))
		if w > 0 && h > 0 {
			return ImageMeta{Width: w, Height: h, Format: "gif"}, true
		}
	}

	// 3. WebP: "RIFF" .... "WEBP" + chunk ("VP8 ", "VP8L", "VP8X")
	if len(data) >= 30 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		chunk := string(data[12:16])
		switch chunk {
		case "VP8X":
			w := (uint32(data[24]) | uint32(data[25])<<8 | uint32(data[26])<<16) + 1
			h := (uint32(data[27]) | uint32(data[28])<<8 | uint32(data[29])<<16) + 1
			if w > 0 && h > 0 {
				return ImageMeta{Width: w, Height: h, Format: "webp"}, true
			}
		case "VP8L":
			if data[20] == 0x2F {
				bits := binary.LittleEndian.Uint32(data[21:25])
				w := (bits & 0x3FFF) + 1
				h := ((bits >> 14) & 0x3FFF) + 1
				return ImageMeta{Width: w, Height: h, Format: "webp"}, true
			}
		case "VP8 ":
			if data[23] == 0x9D && data[24] == 0x01 && data[25] == 0x2A {
				w := uint32(binary.LittleEndian.Uint16(data[26:28]) & 0x3FFF)
				h := uint32(binary.LittleEndian.Uint16(data[28:30]) & 0x3FFF)
				if w > 0 && h > 0 {
					return ImageMeta{Width: w, Height: h, Format: "webp"}, true
				}
			}
		}
	}

	// 4. JPEG: SOI 0xFF 0xD8 followed by marker segments; advance by segment length to avoid EXIF thumbnail traps!
	if len(data) >= 4 && data[0] == 0xFF && data[1] == 0xD8 {
		if meta, ok := sniffJPEG(data); ok {
			return meta, true
		}
	}

	// 5. SVG: XML / <svg ...> tag within first 4KiB
	if meta, ok := sniffSVG(data); ok {
		return meta, true
	}

	return ImageMeta{}, false
}

func sniffJPEG(data []byte) (ImageMeta, bool) {
	pos := 2
	n := len(data)
	for pos+4 <= n {
		if data[pos] != 0xFF {
			pos++
			continue
		}
		// Skip fill 0xFF bytes
		for pos < n && data[pos] == 0xFF {
			pos++
		}
		if pos >= n {
			break
		}
		marker := data[pos]
		pos++

		// Standalone markers without length
		if marker == 0xD8 || (marker >= 0xD0 && marker <= 0xD7) || marker == 0x01 {
			continue
		}
		// EOI or SOS stops header scan
		if marker == 0xD9 || marker == 0xDA {
			break
		}
		if pos+2 > n {
			break
		}
		segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if segLen < 2 || pos+segLen > n {
			break
		}

		// SOF0..SOF15 except DHT(0xC4), JPG(0xC8), DAC(0xCC)
		if marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC {
			if segLen >= 7 {
				h := uint32(binary.BigEndian.Uint16(data[pos+3 : pos+5]))
				w := uint32(binary.BigEndian.Uint16(data[pos+5 : pos+7]))
				if w > 0 && h > 0 {
					return ImageMeta{Width: w, Height: h, Format: "jpeg"}, true
				}
			}
			break
		}
		pos += segLen
	}
	return ImageMeta{}, false
}

func sniffSVG(data []byte) (ImageMeta, bool) {
	limit := len(data)
	if limit > 4096 {
		limit = 4096
	}
	head := strings.TrimSpace(string(data[:limit]))
	idx := strings.Index(strings.ToLower(head), "<svg")
	if idx < 0 {
		return ImageMeta{}, false
	}
	tag := head[idx:]
	closeIdx := strings.IndexByte(tag, '>')
	if closeIdx < 0 {
		return ImageMeta{}, false
	}
	openTag := tag[:closeIdx]

	w, okW := extractSVGAttrNum(openTag, "width")
	h, okH := extractSVGAttrNum(openTag, "height")
	if okW && okH && w > 0 && h > 0 {
		return ImageMeta{Width: w, Height: h, Format: "svg"}, true
	}

	if vb := extractSVGAttrRaw(openTag, "viewBox"); vb != "" {
		fields := strings.Fields(strings.ReplaceAll(vb, ",", " "))
		if len(fields) == 4 {
			fw, errW := strconv.ParseFloat(fields[2], 64)
			fh, errH := strconv.ParseFloat(fields[3], 64)
			if errW == nil && errH == nil && fw > 0 && fh > 0 {
				return ImageMeta{Width: uint32(fw + 0.5), Height: uint32(fh + 0.5), Format: "svg"}, true
			}
		}
	}
	return ImageMeta{}, false
}

func extractSVGAttrRaw(tag, attrName string) string {
	lower := strings.ToLower(tag)
	needle := strings.ToLower(attrName) + "="
	pos := 0
	for {
		i := strings.Index(lower[pos:], needle)
		if i < 0 {
			return ""
		}
		abs := pos + i
		if abs > 0 {
			prev := lower[abs-1]
			if prev != ' ' && prev != '\t' && prev != '\n' && prev != '\r' {
				pos = abs + len(needle)
				continue
			}
		}
		valStart := abs + len(needle)
		if valStart >= len(tag) {
			return ""
		}
		quote := tag[valStart]
		if quote != '"' && quote != '\'' {
			return ""
		}
		end := strings.IndexByte(tag[valStart+1:], quote)
		if end < 0 {
			return ""
		}
		return strings.TrimSpace(tag[valStart+1 : valStart+1+end])
	}
}

func extractSVGAttrNum(tag, attrName string) (uint32, bool) {
	raw := extractSVGAttrRaw(tag, attrName)
	if raw == "" || strings.HasSuffix(raw, "%") {
		return 0, false
	}
	raw = strings.TrimSuffix(strings.TrimSpace(raw), "px")
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || f <= 0 {
		return 0, false
	}
	return uint32(f + 0.5), true
}
