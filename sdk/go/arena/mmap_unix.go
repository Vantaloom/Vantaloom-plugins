//go:build !windows

package arena

import (
	"os"
	"sync"
	"syscall"
)

// MappedFile holds a read-only OS memory-mapped view of a file.
type MappedFile struct {
	data []byte
	once sync.Once
}

// MapFileReadOnly maps the entire contents of f into read-only virtual memory.
func MapFileReadOnly(f *os.File) (*MappedFile, error) {
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := st.Size()
	if size == 0 {
		return &MappedFile{}, nil
	}
	data, err := syscall.Mmap(int(f.Fd()), 0, int(size), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	return &MappedFile{data: data}, nil
}

func (m *MappedFile) Bytes() []byte {
	if m == nil {
		return nil
	}
	return m.data
}

func (m *MappedFile) Close() error {
	if m == nil {
		return nil
	}
	var closeErr error
	m.once.Do(func() {
		if len(m.data) > 0 {
			closeErr = syscall.Munmap(m.data)
			m.data = nil
		}
	})
	return closeErr
}
