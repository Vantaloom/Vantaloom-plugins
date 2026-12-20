package filehistory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"vantaloom.dev/sdk/go/fsutil"
)

// LocalMachineID 是本机的机器 id（MutationChange.MachineID）。
const LocalMachineID = "local"

// NormalizeMachineID 规范化机器 id：空、"local"、"this-machine"（不分大小写）都是本机。
func NormalizeMachineID(machineID string) string {
	machineID = strings.TrimSpace(machineID)
	if machineID == "" || strings.EqualFold(machineID, LocalMachineID) || strings.EqualFold(machineID, "this-machine") {
		return LocalMachineID
	}
	return machineID
}

// MutationPathKey 是 (机器, 路径) 的稳定身份，与账本自己的比较规则一致（Windows 上不分
// 大小写）。回退时用它合并同一文件的多次改动。
func MutationPathKey(machineID string, path string) string {
	return NormalizeMachineID(machineID) + "\x00" + comparePath(filepath.Clean(path))
}

// comparePath 是路径比较用的形态：Windows 上不分大小写。
func comparePath(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

func samePath(left string, right string) bool {
	return comparePath(filepath.Clean(left)) == comparePath(filepath.Clean(right))
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// readFileLimited 读至多 limit 字节；文件比 limit 大时 truncated=true。
func readFileLimited(ctx context.Context, path string, limit int64) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, false, err
	}
	truncated := int64(len(data)) > limit
	if truncated {
		data = data[:limit]
	}
	return data, truncated, ctx.Err()
}

// writeFileAtomic 同目录临时文件 + 改名（读者永远看不到写了一半的文件）。
func writeFileAtomic(path string, data []byte) error {
	return fsutil.AtomicWriteFile(path, data, true)
}

// changeKind 是一处改动的种类：created / modified / deleted。
func changeKind(beforeExists bool, afterExists bool) string {
	if beforeExists && afterExists {
		return "modified"
	}
	if !beforeExists && afterExists {
		return "created"
	}
	return "deleted"
}
