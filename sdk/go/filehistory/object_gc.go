package filehistory

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

// DefaultGCGrace 是回收的宽限期：修改时间在这之内的对象不回收。它挡住「对象刚写、引用
// 还没落盘」那一段——编辑是毫秒级，但工作区扫描要先写完整个根目录的对象、最后才写索引，
// 大仓库能到几分钟。已有对象被再次引用时 Put 会刷新修改时间。
const DefaultGCGrace = 24 * time.Hour

// GCResult 是一次回收的统计。
type GCResult struct {
	// Objects / Bytes：删掉的对象个数与落盘字节数。
	Objects int64
	Bytes   int64
	// TempFiles：删掉的过了宽限期的临时文件残留（写对象时进程死掉留下的）。
	TempFiles int64
}

// GC 回收没有被引用、且修改时间早于 now-grace 的对象，以及过了宽限期的临时文件残留。
//
// referencedSHAs 必须返回完整的引用集合（键是 64 位小写十六进制 sha256；账本用
// Ledger.CollectObjectSHAs、扫描索引用 ReadIndexObjectSHAs 收集）。它返回错误、返回 nil、
// 或含有不是 sha256 的键时，一个对象都不删（fail closed）。单个文件删不掉不挡别的，
// 错误汇总返回。
func GC(store *ObjectStore, referencedSHAs func() (map[string]bool, error), grace time.Duration) (GCResult, error) {
	var result GCResult
	if store == nil {
		return result, errors.New("filehistory: gc: object store is nil")
	}
	if referencedSHAs == nil {
		return result, errors.New("filehistory: gc: no reference source, nothing deleted")
	}
	if grace <= 0 {
		return result, fmt.Errorf("filehistory: gc: grace must be positive, got %s", grace)
	}
	referenced, err := referencedSHAs()
	if err != nil {
		return result, fmt.Errorf("filehistory: gc: reference set unavailable, nothing deleted: %w", err)
	}
	if referenced == nil {
		return result, errors.New("filehistory: gc: reference set is nil, nothing deleted")
	}
	for sha := range referenced {
		if !isSHA256Hex(sha) {
			return result, fmt.Errorf("filehistory: gc: reference set has a non-sha256 key %q, nothing deleted", sha)
		}
	}

	// 空了的分桶目录（至多 256 个）留着：删它会和并发的 Put（先建目录、再建临时文件）抢。
	cutoff := time.Now().Add(-grace)
	var removeErrs []error
	walkErr := store.walk(func(object ObjectInfo) error {
		if referenced[object.SHA] || object.ModTime.After(cutoff) {
			return nil
		}
		if err := store.Remove(object.SHA); err != nil {
			removeErrs = append(removeErrs, err)
			return nil
		}
		result.Objects++
		result.Bytes += object.Size
		return nil
	}, func(path string, modTime time.Time) error {
		if !modTime.Before(cutoff) {
			return nil
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			removeErrs = append(removeErrs, fmt.Errorf("filehistory: remove temp file %s: %w", path, err))
			return nil
		}
		result.TempFiles++
		return nil
	})
	return result, errors.Join(append([]error{walkErr}, removeErrs...)...)
}
