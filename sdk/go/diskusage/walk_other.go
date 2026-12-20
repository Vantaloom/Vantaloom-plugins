//go:build !windows

package diskusage

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// Linux / macOS: ReadDir, then lstat each entry (Linux has no directory read that carries sizes; macOS's
// getattrlistbulk is a later optimisation). Allocated size is st_blocks × 512. Symlinks are not followed.

func walkDir(root string, total *Size) error {
	stack := []string{root}
	for len(stack) > 0 {
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			if e.IsDir() {
				stack = append(stack, p)
				continue
			}
			if e.Type()&fs.ModeSymlink != 0 || !e.Type().IsRegular() {
				continue
			}
			info, err := e.Info()
			if err != nil {
				if os.IsNotExist(err) {
					continue // removed while walking
				}
				return err
			}
			total.Add(fileSize(p, info))
		}
	}
	return nil
}

func fileSize(_ string, st fs.FileInfo) Size {
	if st.Mode()&fs.ModeSymlink != 0 || !st.Mode().IsRegular() {
		return Size{}
	}
	s := Size{Logical: uint64(st.Size()), Allocated: uint64(st.Size()), Files: 1}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		s.Allocated = uint64(sys.Blocks) * 512
	}
	return s
}
