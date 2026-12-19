//go:build windows

package harness

import (
	"sync"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

const mbErrInvalidChars = 0x00000008 // MB_ERR_INVALID_CHARS

var (
	kernel32    = windows.NewLazySystemDLL("kernel32.dll")
	procOEMCP   = kernel32.NewProc("GetOEMCP")
	legacyOnce  sync.Once
	legacyPages []uint32
)

// legacyCodePages are the code pages console programs fall back to on this machine: the OEM page (what
// cmd.exe built-ins and redirected console output use) first, then the ANSI page.
func legacyCodePages() []uint32 {
	legacyOnce.Do(func() {
		seen := map[uint32]bool{65001: true} // UTF-8 was already tried
		add := func(cp uint32) {
			if cp != 0 && !seen[cp] {
				seen[cp] = true
				legacyPages = append(legacyPages, cp)
			}
		}
		if procOEMCP.Find() == nil {
			cp, _, _ := procOEMCP.Call()
			add(uint32(cp))
		}
		add(windows.GetACP())
	})
	return legacyPages
}

// decodeSystemCodePage decodes `raw` strictly with this machine's OEM, then ANSI code page.
func decodeSystemCodePage(raw []byte) (string, bool) {
	for _, cp := range legacyCodePages() {
		if text, ok := decodeCodePage(cp, raw); ok {
			return text, true
		}
	}
	return "", false
}

func decodeCodePage(cp uint32, raw []byte) (string, bool) {
	if len(raw) == 0 {
		return "", true
	}
	n, err := windows.MultiByteToWideChar(cp, mbErrInvalidChars, &raw[0], int32(len(raw)), nil, 0)
	if err != nil || n <= 0 {
		return "", false
	}
	buf := make([]uint16, n)
	n, err = windows.MultiByteToWideChar(cp, mbErrInvalidChars, &raw[0], int32(len(raw)), &buf[0], n)
	if err != nil || n <= 0 {
		return "", false
	}
	return string(utf16.Decode(buf[:n])), true
}
