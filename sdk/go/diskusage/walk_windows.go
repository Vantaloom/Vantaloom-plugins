//go:build windows

package diskusage

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows: one directory handle, read with GetFileInformationByHandleEx(FileFullDirectoryInfo) into a 64 KiB buffer —
// each batch carries every entry's content size (EndOfFile) and allocated size, so no file is opened or stat'ed on its
// own. Reparse points (symlinks, junctions, mount points) are not followed.

const dirBufferSize = 64 << 10

// FILE_FULL_DIR_INFO field offsets.
const (
	offNextEntry      = 0
	offEndOfFile      = 40
	offAllocationSize = 48
	offAttributes     = 56
	offNameLength     = 60
	offName           = 68
)

func walkDir(root string, total *Size) error {
	stack := []string{root}
	buf := make([]byte, dirBufferSize)
	for len(stack) > 0 {
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		subdirs, err := readDirBatch(dir, buf, total)
		if err != nil {
			return err
		}
		stack = append(stack, subdirs...)
	}
	return nil
}

func readDirBatch(dir string, buf []byte, total *Size) ([]string, error) {
	p, err := windows.UTF16PtrFromString(longPath(dir))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return nil, &fs.PathError{Op: "open", Path: dir, Err: fs.ErrNotExist}
		}
		return nil, &fs.PathError{Op: "open", Path: dir, Err: err}
	}
	defer windows.CloseHandle(h)

	var subdirs []string
	for {
		err := windows.GetFileInformationByHandleEx(h, windows.FileFullDirectoryInfo, &buf[0], uint32(len(buf)))
		if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
			return subdirs, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read directory %s: %w", dir, err)
		}
		for off := 0; ; {
			if off+offName > len(buf) {
				return nil, fmt.Errorf("read directory %s: malformed entry at %d", dir, off)
			}
			e := buf[off:]
			attrs := binary.LittleEndian.Uint32(e[offAttributes:])
			nameLen := int(binary.LittleEndian.Uint32(e[offNameLength:]))
			if offName+nameLen > len(e) {
				return nil, fmt.Errorf("read directory %s: malformed name at %d", dir, off)
			}
			name := utf16Name(e[offName : offName+nameLen])
			switch {
			case name == "." || name == "..":
			case attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0:
				// A link: neither followed nor counted as a file.
			case attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0:
				subdirs = append(subdirs, filepath.Join(dir, name))
			default:
				total.Logical += binary.LittleEndian.Uint64(e[offEndOfFile:])
				total.Allocated += binary.LittleEndian.Uint64(e[offAllocationSize:])
				total.Files++
			}
			next := int(binary.LittleEndian.Uint32(e[offNextEntry:]))
			if next == 0 {
				break
			}
			off += next
		}
	}
}

func utf16Name(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	u := unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2)
	return string(utf16.Decode(u))
}

// longPath lets paths past MAX_PATH be opened (conversation folders nest deep).
func longPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil || len(abs) < 2 || abs[:2] == `\\` {
		return p
	}
	return `\\?\` + abs
}

// fileSize measures a single file: its allocated size comes from GetCompressedFileSize (sparse / compressed aware).
func fileSize(path string, st fs.FileInfo) Size {
	if !st.Mode().IsRegular() {
		return Size{} // a link or junction: not followed, not a file
	}
	s := Size{Logical: uint64(st.Size()), Allocated: uint64(st.Size()), Files: 1}
	p, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return s
	}
	var high uint32
	low, err := getCompressedFileSize(p, &high)
	if err == nil {
		s.Allocated = uint64(high)<<32 | uint64(low)
	}
	return s
}

var procGetCompressedFileSizeW = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCompressedFileSizeW")

func getCompressedFileSize(p *uint16, high *uint32) (uint32, error) {
	r, _, e := procGetCompressedFileSizeW.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(high)))
	if uint32(r) == 0xFFFFFFFF && e != windows.ERROR_SUCCESS {
		return 0, e
	}
	return uint32(r), nil
}
