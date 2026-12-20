//go:build windows

package arena

import (
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// MappedFile holds a read-only OS memory-mapped view of a file.
type MappedFile struct {
	data    []byte
	mapping windows.Handle
	once    sync.Once
}

// MapFileReadOnly maps the entire contents of f into read-only virtual memory.
// Empty files return an empty slice without creating an OS mapping.
func MapFileReadOnly(f *os.File) (*MappedFile, error) {
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := st.Size()
	if size == 0 {
		return &MappedFile{}, nil
	}

	h, err := windows.CreateFileMapping(windows.Handle(f.Fd()), nil, windows.PAGE_READONLY, 0, 0, nil)
	if err != nil {
		return nil, err
	}
	addr, err := windows.MapViewOfFile(h, windows.FILE_MAP_READ, 0, 0, uintptr(size))
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, err
	}
	base := unsafe.Add(unsafe.Pointer(nil), addr)
	slice := unsafe.Slice((*byte)(base), int(size))
	return &MappedFile{
		data:    slice,
		mapping: h,
	}, nil
}

// Bytes returns the read-only mapped byte slice.
func (m *MappedFile) Bytes() []byte {
	if m == nil {
		return nil
	}
	return m.data
}

// Close unmaps the memory view and releases OS handles idempotently.
func (m *MappedFile) Close() error {
	if m == nil {
		return nil
	}
	var closeErr error
	m.once.Do(func() {
		if len(m.data) > 0 {
			addr := uintptr(unsafe.Pointer(unsafe.SliceData(m.data)))
			m.data = nil
			if err := windows.UnmapViewOfFile(addr); err != nil {
				closeErr = err
			}
		}
		if m.mapping != 0 {
			if err := windows.CloseHandle(m.mapping); err != nil && closeErr == nil {
				closeErr = err
			}
			m.mapping = 0
		}
	})
	return closeErr
}
