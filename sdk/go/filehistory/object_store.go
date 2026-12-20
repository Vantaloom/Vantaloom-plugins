package filehistory

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 内容寻址对象仓：全局一份，根目录由调用方给（例如 <数据目录>/objects）。对象文件在
// `<root>/sha256/<前两位>/<sha256>`，引用串（FileSnapshot.ObjectRef）是
// `objects/sha256/<前两位>/<sha256>`。名字恒为原始内容的 sha256，文件里的字节可能是
// 压缩存放的（object_codec.go）。

// maxObjectBytes 是单个对象的上限。
const maxObjectBytes = 64 * 1024 * 1024

// ErrObjectTooLarge：内容超过单个对象上限（64 MiB）。
var ErrObjectTooLarge = errors.New("filehistory: content exceeds the 64 MiB object limit")

const objectRefPrefix = "objects/sha256/"

// ObjectStore 是内容寻址对象仓。并发安全（同一内容并发写入，内容按定义相同）。
type ObjectStore struct {
	root string
}

// ObjectInfo 是 Walk 看到的一个对象：SHA 是原始内容的 sha256，Size 是落盘大小。
type ObjectInfo struct {
	SHA     string
	Size    int64
	ModTime time.Time
}

// OpenObjectStore 打开（必要时创建）根目录为 root 的对象仓。root 必须是绝对路径。
func OpenObjectStore(root string) (*ObjectStore, error) {
	if strings.TrimSpace(root) == "" || !filepath.IsAbs(root) {
		return nil, fmt.Errorf("filehistory: object store root must be an absolute path, got %q", root)
	}
	root = filepath.Clean(root)
	if err := os.MkdirAll(filepath.Join(root, "sha256"), 0o755); err != nil {
		return nil, fmt.Errorf("filehistory: create object store: %w", err)
	}
	return &ObjectStore{root: root}, nil
}

// Root 是对象仓根目录。
func (store *ObjectStore) Root() string {
	return store.root
}

// ObjectRefForSHA 给出 sha256 对应的引用串 `objects/sha256/<2>/<64>`（不是 sha256 时返回 ""）。
func ObjectRefForSHA(sha string) string {
	sha = strings.ToLower(strings.TrimSpace(sha))
	if !isSHA256Hex(sha) {
		return ""
	}
	return objectRefPrefix + sha[:2] + "/" + sha
}

// ParseObjectRef 认出内容寻址的对象引用 `objects/sha256/<2 hex>/<64 hex>`，返回小写 sha256。
func ParseObjectRef(ref string) (string, bool) {
	ref = filepath.ToSlash(strings.TrimSpace(ref))
	parts := strings.Split(ref, "/")
	if len(parts) != 4 || parts[0] != "objects" || parts[1] != "sha256" {
		return "", false
	}
	bucket, sha := strings.ToLower(parts[2]), strings.ToLower(parts[3])
	if len(bucket) != 2 || !isSHA256Hex(sha) || !strings.HasPrefix(sha, bucket) {
		return "", false
	}
	return sha, true
}

// isSHA256Hex：64 位小写十六进制。
func isSHA256Hex(value string) bool {
	if len(value) != 64 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func (store *ObjectStore) objectPath(sha string) (string, error) {
	if !isSHA256Hex(sha) {
		return "", fmt.Errorf("filehistory: invalid object sha256 %q", sha)
	}
	return filepath.Join(store.root, "sha256", sha[:2], sha), nil
}

// Put 存一份内容，返回原始内容的 sha256。已经存在就只刷新修改时间（GC 的宽限期按它算：
// 一个早就存在、此刻又被一条新记录引用的对象，在那条记录落盘之前不能被当成「没人引用的
// 老对象」扫掉）。超过 64 MiB 返回 ErrObjectTooLarge。
func (store *ObjectStore) Put(data []byte) (string, error) {
	if len(data) > maxObjectBytes {
		return "", fmt.Errorf("%w: %d bytes", ErrObjectTooLarge, len(data))
	}
	sha := sha256Hex(data)
	path, err := store.objectPath(sha)
	if err != nil {
		return "", err
	}
	if err := writeObjectFile(path, data); err != nil {
		return "", fmt.Errorf("filehistory: write object %s: %w", sha, err)
	}
	return sha, nil
}

// writeObjectFile 原子写一个对象：同目录临时文件 + 改名；已存在只刷新 mtime。
func writeObjectFile(path string, data []byte) error {
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		now := time.Now()
		return os.Chtimes(path, now, now)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	payload, err := encodeObjectBytes(data)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".obj-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		// 并发写同一个对象：另一方先改名成功了，内容按定义相同。
		if info, statErr := os.Stat(path); statErr == nil && !info.IsDir() {
			return nil
		}
		return err
	}
	return nil
}

// Get 读一个对象的原始内容。不存在时错误满足 errors.Is(err, fs.ErrNotExist)。
func (store *ObjectStore) Get(sha string) ([]byte, error) {
	path, err := store.objectPath(sha)
	if err != nil {
		return nil, err
	}
	stored, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("filehistory: read object %s: %w", sha, err)
	}
	return decodeObjectBytes(stored, sha)
}

// Has 报告对象是否存在。
func (store *ObjectStore) Has(sha string) (bool, error) {
	path, err := store.objectPath(sha)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(path)
	if err == nil {
		return !info.IsDir(), nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return false, fmt.Errorf("filehistory: stat object %s: %w", sha, err)
}

// Remove 删除一个对象（幂等：不存在不算错）。
func (store *ObjectStore) Remove(sha string) error {
	path, err := store.objectPath(sha)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("filehistory: remove object %s: %w", sha, err)
	}
	return nil
}

// Walk 逐个访问仓里的对象（临时文件残留与不认识的文件不访问）。fn 返回错误即停止并
// 原样返回；目录读不了也返回错误。
func (store *ObjectStore) Walk(fn func(ObjectInfo) error) error {
	return store.walk(fn, nil)
}

func isObjectTempName(name string) bool {
	return strings.HasPrefix(name, ".obj-") && strings.HasSuffix(name, ".tmp")
}

func (store *ObjectStore) walk(visitObject func(ObjectInfo) error, visitTemp func(path string, modTime time.Time) error) error {
	base := filepath.Join(store.root, "sha256")
	err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == base && errors.Is(walkErr, fs.ErrNotExist) {
				return filepath.SkipDir
			}
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		name := entry.Name()
		if isObjectTempName(name) {
			if visitTemp == nil {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil // 临时文件刚被改名走
				}
				return err
			}
			return visitTemp(path, info.ModTime())
		}
		if !isSHA256Hex(name) || filepath.Base(filepath.Dir(path)) != name[:2] {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil // 遍历途中被删掉了
			}
			return err
		}
		return visitObject(ObjectInfo{SHA: name, Size: info.Size(), ModTime: info.ModTime()})
	})
	if err != nil {
		return fmt.Errorf("filehistory: walk object store: %w", err)
	}
	return nil
}

// ErrContentNotSaved：这一版是在「不保存内容」时记下的，只有指纹没有内容。包着
// fs.ErrNotExist，「内容拿不到」的分支照常生效。
var ErrContentNotSaved = fmt.Errorf("filehistory: this version was recorded without saving its content: %w", fs.ErrNotExist)

// ErrContentNotCaptured：这一版超过了单文件上限或扫描的总量上限，只记了大小与修改时间。
var ErrContentNotCaptured = fmt.Errorf("filehistory: this version's content was not captured (over the size limits): %w", fs.ErrNotExist)

// ReadSnapshot 读一份文件状态的内容。不存在的状态、没存内容的（Unsaved）、没捕获内容的、
// 目录，都返回满足 errors.Is(err, fs.ErrNotExist) 的错误；对象被回收了同样如此。
func (store *ObjectStore) ReadSnapshot(snapshot FileSnapshot) ([]byte, error) {
	if !snapshot.Exists {
		return nil, fmt.Errorf("filehistory: the file does not exist in this state: %w", fs.ErrNotExist)
	}
	if snapshot.IsDir {
		return nil, fmt.Errorf("filehistory: this state is a directory: %w", fs.ErrNotExist)
	}
	if strings.TrimSpace(snapshot.ObjectRef) == "" {
		if snapshot.Unsaved {
			return nil, ErrContentNotSaved
		}
		return nil, ErrContentNotCaptured
	}
	sha, ok := ParseObjectRef(snapshot.ObjectRef)
	if !ok {
		return nil, fmt.Errorf("filehistory: invalid object ref %q", snapshot.ObjectRef)
	}
	data, err := store.Get(sha)
	if err != nil && errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("filehistory: the content snapshot of this version has been garbage-collected: %w", err)
	}
	return data, err
}
