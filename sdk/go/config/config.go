// Package config provides CAS-guarded, crash-safe atomic JSON configuration stores
// (resistant to power loss torn writes and Windows NTFS `SHARING_VIOLATION` transient locks)
// and opaque `SecretRef` handles backed by the Kernel's `VaultService`.
package config

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const SecretScheme = "vault://"

var (
	ErrRevisionMismatch = errors.New("config: optimistic concurrency revision mismatch")
	ErrInvalidSecretRef = errors.New("config: invalid vault secret reference")
	ErrSecretNotFound   = errors.New("config: secret not found in vault")
	ErrVaultCorrupt     = errors.New("密钥库已损坏")
)

// SecretRef references an encrypted credential stored inside Kernel's VaultService (`vault://<scope>/<key>`),
// ensuring plaintext API keys or tokens never land in regular JSON settings files.
type SecretRef string

func NewSecretRef(scope, key string) (SecretRef, error) {
	scope = strings.TrimSpace(scope)
	key = strings.TrimSpace(key)
	if scope == "" || key == "" || strings.Contains(scope, "/") {
		return "", fmt.Errorf("%w: scope=%q key=%q", ErrInvalidSecretRef, scope, key)
	}
	return SecretRef(SecretScheme + scope + "/" + key), nil
}

func (r SecretRef) Parse() (scope, key string, err error) {
	s := string(r)
	if !strings.HasPrefix(s, SecretScheme) {
		return "", "", fmt.Errorf("%w: missing %s prefix", ErrInvalidSecretRef, SecretScheme)
	}
	rest := strings.TrimPrefix(s, SecretScheme)
	idx := strings.IndexByte(rest, '/')
	if idx <= 0 || idx == len(rest)-1 {
		return "", "", fmt.Errorf("%w: %q", ErrInvalidSecretRef, s)
	}
	return rest[:idx], rest[idx+1:], nil
}

// Vault defines the interface exposed by Kernel's encrypted credential store.
type Vault interface {
	PutSecret(ctx context.Context, scope, key string, plaintext []byte) (SecretRef, error)
	ResolveSecret(ctx context.Context, ref SecretRef) ([]byte, error)
	DeleteSecret(ctx context.Context, ref SecretRef) error
}

// WriteFileAtomic writes data to a sibling temp file, fsyncs it to persistent media,
// and atomically renames it over path with bounded exponential retry for transient Windows file locks.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	var rnd [6]byte
	_, _ = rand.Read(rnd[:])
	tmpPath := fmt.Sprintf("%s.tmp.%s", path, hex.EncodeToString(rnd[:]))

	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	syncErr := f.Sync()
	closeErr := f.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}

	// Retry atomic rename briefly on Windows in case antivirus / search indexer holds a transient handle.
	var renameErr error
	for attempt := 0; attempt < 6; attempt++ {
		renameErr = os.Rename(tmpPath, path)
		if renameErr == nil {
			return nil
		}
		time.Sleep(time.Duration(10*(1<<attempt)) * time.Millisecond)
	}
	_ = os.Remove(tmpPath)
	return renameErr
}

type persistedEnvelope[T any] struct {
	Revision  uint64 `json:"revision"`
	UpdatedAt int64  `json:"updatedAtUnixMs"`
	Data      T      `json:"data"`
}

// Store manages typed JSON configuration at a file path with in-memory snapshot caching and CAS writes.
type Store[T any] struct {
	path     string
	defaults T

	mu        sync.RWMutex
	revision  uint64
	updatedAt int64
	value     T
}

// OpenStore is an ergonomic alias for LoadStore.
func OpenStore[T any](path string, defaults T) (*Store[T], error) {
	return LoadStore(path, defaults)
}

func cloneStoreValue[T any](v T) T {
	if c, ok := any(v).(interface{ Clone() T }); ok {
		return c.Clone()
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var cp T
	if err := json.Unmarshal(raw, &cp); err != nil {
		return v
	}
	return cp
}

// SetAside renames a file that cannot be read, so that what is in it is not lost, and returns its new name.
func SetAside(path string) (string, error) {
	aside := fmt.Sprintf("%s.corrupt-%d", path, time.Now().UnixNano())
	return aside, os.Rename(path, aside)
}

// LoadStore initializes a Store from path, or with defaults if the file does not yet exist. One damaged file must not
// keep the program from starting: it is set aside, the log says so, and the defaults count.
func LoadStore[T any](path string, defaults T) (*Store[T], error) {
	s := &Store[T]{
		path:     path,
		defaults: cloneStoreValue(defaults),
		value:    cloneStoreValue(defaults),
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var env persistedEnvelope[T]
	if err := json.Unmarshal(raw, &env); err != nil {
		aside, asideErr := SetAside(path)
		if asideErr != nil {
			return nil, fmt.Errorf("配置文件 %s 已损坏：%w", path, errors.Join(err, asideErr))
		}
		log.Printf("[config] %s is damaged (kept as %s), starting with the defaults: %v", path, aside, err)
		return s, nil
	}
	s.revision = env.Revision
	s.updatedAt = env.UpdatedAt
	s.value = env.Data
	return s, nil
}

// Get returns an isolated snapshot of the current value and revision (safe against concurrent Update mutations).
func (s *Store[T]) Get() (val T, revision uint64) {
	s.mu.RLock()
	cp := cloneStoreValue(s.value)
	rev := s.revision
	s.mu.RUnlock()
	return cp, rev
}

// Update atomically mutates and persists the configuration.
// If expectedRevision > 0 and does not match the current revision, ErrRevisionMismatch is returned without mutating.
func (s *Store[T]) Update(expectedRevision uint64, mutate func(cur T) (T, error)) (T, uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if expectedRevision > 0 && expectedRevision != s.revision {
		return cloneStoreValue(s.value), s.revision, fmt.Errorf("%w: expected %d, actual %d", ErrRevisionMismatch, expectedRevision, s.revision)
	}
	nextVal, err := mutate(cloneStoreValue(s.value))
	if err != nil {
		return cloneStoreValue(s.value), s.revision, err
	}

	nextRev := s.revision + 1
	nowMs := time.Now().UnixMilli()
	env := persistedEnvelope[T]{
		Revision:  nextRev,
		UpdatedAt: nowMs,
		Data:      nextVal,
	}
	encoded, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return cloneStoreValue(s.value), s.revision, err
	}
	encoded = append(encoded, '\n')
	if err := WriteFileAtomic(s.path, encoded, 0o600); err != nil {
		return cloneStoreValue(s.value), s.revision, err
	}

	s.value = cloneStoreValue(nextVal)
	s.revision = nextRev
	s.updatedAt = nowMs
	return cloneStoreValue(s.value), s.revision, nil
}
