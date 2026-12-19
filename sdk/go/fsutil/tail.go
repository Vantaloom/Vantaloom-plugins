package fsutil

import (
	"bytes"
	"io"
	"os"
	"strings"
)

// ReadTail reads the last maxBytes of a file another process may still be writing (a command's output). When the
// file is longer, the cut-off first line is dropped and truncated is true. `\r\n` becomes `\n`; a bare `\r` (a
// progress line redrawn in place) is kept for the viewer; invalid UTF-8 becomes U+FFFD.
func ReadTail(path string, maxBytes int) (text string, truncated bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", false, err
	}
	start := int64(0)
	if maxBytes > 0 && st.Size() > int64(maxBytes) {
		start = st.Size() - int64(maxBytes)
		truncated = true
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return "", false, err
	}
	raw, err := io.ReadAll(io.LimitReader(f, st.Size()-start))
	if err != nil {
		return "", false, err
	}
	if truncated {
		if i := bytes.IndexByte(raw, '\n'); i >= 0 {
			raw = raw[i+1:]
		}
	}
	return strings.ReplaceAll(strings.ToValidUTF8(string(raw), "�"), "\r\n", "\n"), truncated, nil
}
