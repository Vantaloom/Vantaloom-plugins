package fsutil

import (
	"bytes"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// What a file's bytes are, for showing them (shared by workspace-files and machine-files).

// MaxInlineFileBytes bounds a file sent whole to the workbench (text or an image as a data URL).
const MaxInlineFileBytes = 8 << 20

var imageMimeByExt = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".svg":  "image/svg+xml",
	".ico":  "image/x-icon",
	".bmp":  "image/bmp",
}

// ImageMime is the image type a file name says it is (by extension); ok=false: not an image the workbench shows.
func ImageMime(name string) (mime string, ok bool) {
	mime, ok = imageMimeByExt[strings.ToLower(filepath.Ext(name))]
	return mime, ok
}

// LikelyBinary: the bytes are not text (a NUL in the first 8 KiB, or invalid UTF-8).
func LikelyBinary(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	sniff := data
	if len(sniff) > 8192 {
		sniff = sniff[:8192]
	}
	if bytes.IndexByte(sniff, 0) >= 0 {
		return true
	}
	return !utf8.Valid(data)
}
