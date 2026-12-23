package config

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect"
	kernelv1 "vantaloom.dev/proto/gen/vantaloom/kernel/v1"
	"vantaloom.dev/proto/gen/vantaloom/kernel/v1/kernelv1connect"
)

const aesVaultKeyBytes = 32

type encryptedVaultRecord struct {
	NonceB64      string `json:"nonce"`
	CiphertextB64 string `json:"ciphertext"`
}

type aesVaultFile struct {
	Version int                             `json:"version"`
	Entries map[string]encryptedVaultRecord `json:"entries"`
}

// AESVault implements `Vault` using AES-256-GCM with CSPRNG 96-bit nonces and AAD key binding.
type AESVault struct {
	mu        sync.RWMutex
	storeFile string
	aead      cipher.AEAD
	entries   map[string]encryptedVaultRecord
}

var _ Vault = (*AESVault)(nil)

const vaultAdvice = "有备份就放回备份；没有的话，把同一个文件夹里的 vault.key 和 vault.json 都改名，再启动，然后重新填写保存过的密钥"

// OpenAESVault opens or initializes an owner-only (`0700`/`0600`) AES-256-GCM Vault inside vaultDir.
func OpenAESVault(vaultDir string) (*AESVault, error) {
	if err := os.MkdirAll(vaultDir, 0o700); err != nil {
		return nil, err
	}
	keyPath := filepath.Join(vaultDir, "vault.key")
	masterKey, err := loadOrCreateAESKey(keyPath)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	storePath := filepath.Join(vaultDir, "vault.json")
	entries := make(map[string]encryptedVaultRecord)
	if raw, rErr := os.ReadFile(storePath); rErr == nil {
		var vf aesVaultFile
		if err := json.Unmarshal(raw, &vf); err != nil {
			return nil, fmt.Errorf("%w：%s：%w。%s", ErrVaultCorrupt, storePath, err, vaultAdvice)
		}
		if vf.Entries != nil {
			entries = vf.Entries
		}
	} else if !errors.Is(rErr, os.ErrNotExist) {
		return nil, rErr
	}

	return &AESVault{
		storeFile: storePath,
		aead:      aead,
		entries:   entries,
	}, nil
}

func loadOrCreateAESKey(path string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err == nil {
		if len(raw) != aesVaultKeyBytes {
			return nil, fmt.Errorf("%w：%s 有 %d 字节，应当是 %d。%s", ErrVaultCorrupt, path, len(raw), aesVaultKeyBytes, vaultAdvice)
		}
		return raw, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取密钥库 %s：%w", path, err)
	}
	key := make([]byte, aesVaultKeyBytes)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := WriteFileAtomic(path, key, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

func vaultAAD(id string) []byte {
	return []byte("vantaloom-vault-v1:" + id)
}

func (v *AESVault) PutSecret(_ context.Context, scope, key string, plaintext []byte) (SecretRef, error) {
	ref, err := NewSecretRef(scope, key)
	if err != nil {
		return "", err
	}
	sc, k, _ := ref.Parse()
	id := sc + "/" + k

	nonce := make([]byte, v.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := v.aead.Seal(nil, nonce, plaintext, vaultAAD(id))

	v.mu.Lock()
	defer v.mu.Unlock()
	v.entries[id] = encryptedVaultRecord{
		NonceB64:      base64.RawStdEncoding.EncodeToString(nonce),
		CiphertextB64: base64.RawStdEncoding.EncodeToString(ct),
	}
	if err := v.persistLocked(); err != nil {
		return "", err
	}
	return ref, nil
}

func (v *AESVault) ResolveSecret(_ context.Context, ref SecretRef) ([]byte, error) {
	sc, k, err := ref.Parse()
	if err != nil {
		return nil, err
	}
	id := sc + "/" + k

	v.mu.RLock()
	rec, ok := v.entries[id]
	v.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSecretNotFound, ref)
	}
	nonce, err := base64.RawStdEncoding.DecodeString(rec.NonceB64)
	if err != nil || len(nonce) != v.aead.NonceSize() {
		return nil, errors.New("vault: corrupt nonce")
	}
	ct, err := base64.RawStdEncoding.DecodeString(rec.CiphertextB64)
	if err != nil {
		return nil, errors.New("vault: corrupt ciphertext")
	}
	plain, err := v.aead.Open(nil, nonce, ct, vaultAAD(id))
	if err != nil {
		return nil, fmt.Errorf("vault: authentication tag verification failed for %s: %w", ref, err)
	}
	return plain, nil
}

func (v *AESVault) DeleteSecret(_ context.Context, ref SecretRef) error {
	sc, k, err := ref.Parse()
	if err != nil {
		return err
	}
	id := sc + "/" + k

	v.mu.Lock()
	defer v.mu.Unlock()
	if _, ok := v.entries[id]; !ok {
		return nil
	}
	delete(v.entries, id)
	return v.persistLocked()
}

// ListKeys returns sorted secret keys stored under `scope`.
func (v *AESVault) ListKeys(scope string) []string {
	prefix := strings.TrimSpace(scope) + "/"
	v.mu.RLock()
	var keys []string
	for k := range v.entries {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, strings.TrimPrefix(k, prefix))
		}
	}
	v.mu.RUnlock()
	slices.Sort(keys)
	return keys
}

// RemoteVault implements `Vault` by delegating exclusively to the Microkernel's single `KernelVaultService`.
// When `client != nil`, RPC errors fail fast and NEVER fall back to a local `AESVault` (preventing split-brain keys).
// `localFallback` is used strictly when `client == nil` (e.g., standalone unit tests without a Kernel URL).
type RemoteVault struct {
	client        kernelv1connect.KernelVaultServiceClient
	localFallback Vault
}

var _ Vault = (*RemoteVault)(nil)

func NewRemoteVault(client kernelv1connect.KernelVaultServiceClient, localFallback Vault) *RemoteVault {
	return &RemoteVault{client: client, localFallback: localFallback}
}

func (r *RemoteVault) PutSecret(ctx context.Context, scope, key string, plaintext []byte) (SecretRef, error) {
	ref, err := NewSecretRef(scope, key)
	if err != nil {
		return "", err
	}
	if r.client != nil {
		_, rpcErr := r.client.PutVaultSecret(ctx, connect.NewRequest(&kernelv1.PutVaultSecretRequest{
			Namespace: scope,
			Key:       key,
			Plaintext: plaintext,
		}))
		if rpcErr != nil {
			return "", rpcErr
		}
		return ref, nil
	}
	if r.localFallback != nil {
		return r.localFallback.PutSecret(ctx, scope, key, plaintext)
	}
	return "", errors.New("vault: kernel vault client is not configured")
}

func (r *RemoteVault) ResolveSecret(ctx context.Context, ref SecretRef) ([]byte, error) {
	scope, key, err := ref.Parse()
	if err != nil {
		return nil, err
	}
	if r.client != nil {
		res, rpcErr := r.client.GetVaultSecret(ctx, connect.NewRequest(&kernelv1.GetVaultSecretRequest{
			Namespace: scope,
			Key:       key,
		}))
		if rpcErr != nil {
			return nil, rpcErr
		}
		if !res.Msg.GetExists() {
			return nil, fmt.Errorf("%w: %s", ErrSecretNotFound, ref)
		}
		return res.Msg.GetPlaintext(), nil
	}
	if r.localFallback != nil {
		return r.localFallback.ResolveSecret(ctx, ref)
	}
	return nil, errors.New("vault: kernel vault client is not configured")
}

func (r *RemoteVault) DeleteSecret(ctx context.Context, ref SecretRef) error {
	scope, key, err := ref.Parse()
	if err != nil {
		return err
	}
	if r.client != nil {
		_, rpcErr := r.client.DeleteVaultSecret(ctx, connect.NewRequest(&kernelv1.DeleteVaultSecretRequest{
			Namespace: scope,
			Key:       key,
		}))
		return rpcErr
	}
	if r.localFallback != nil {
		return r.localFallback.DeleteSecret(ctx, ref)
	}
	return errors.New("vault: kernel vault client is not configured")
}

func (v *AESVault) persistLocked() error {
	data, err := json.MarshalIndent(aesVaultFile{
		Version: 1,
		Entries: v.entries,
	}, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(v.storeFile, data, 0o600)
}
