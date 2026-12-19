package node

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type persistedNodeIdentity struct {
	NodeID string `json:"nodeId"`
}

func isValidNodeID(id string) bool {
	if id == "" || id == LocalID || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_'
		if !ok {
			return false
		}
	}
	return true
}

// LoadOrInitNodeID returns this machine's persistent canonical node ID (e.g. "node-a1b2c3d4e5f6").
// Child plugin processes honor `VTL_NODE_ID` injected by the kernel supervisor; otherwise `<dataDir>/config/node_identity.json` is used.
func LoadOrInitNodeID(dataDir string) (string, error) {
	if envID := strings.TrimSpace(os.Getenv("VTL_NODE_ID")); isValidNodeID(envID) {
		return envID, nil
	}
	return LoadOrInitProfileNodeID(dataDir)
}

// LoadOrInitProfileNodeID loads or generates the persistent canonical node ID strictly from `<dataDir>/config/node_identity.json`
// (adopting `config/loomnet.json` if present), ignoring any ambient `VTL_NODE_ID` process environment variable so
// per-account profiles on the same machine never collide on an inherited env override.
func LoadOrInitProfileNodeID(dataDir string) (string, error) {
	if strings.TrimSpace(dataDir) == "" {
		return LocalID, nil
	}
	cfgDir := filepath.Join(dataDir, "config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		return "", err
	}

	idPath := filepath.Join(cfgDir, "node_identity.json")
	if raw, err := os.ReadFile(idPath); err == nil {
		var doc persistedNodeIdentity
		if json.Unmarshal(raw, &doc) == nil && isValidNodeID(strings.TrimSpace(doc.NodeID)) {
			return strings.TrimSpace(doc.NodeID), nil
		}
	}

	loomPath := filepath.Join(cfgDir, "loomnet.json")
	if raw, err := os.ReadFile(loomPath); err == nil {
		var doc persistedNodeIdentity
		if json.Unmarshal(raw, &doc) == nil && isValidNodeID(strings.TrimSpace(doc.NodeID)) {
			adopted := strings.TrimSpace(doc.NodeID)
			_ = writeIdentityAtomically(idPath, adopted)
			return adopted, nil
		}
	}

	var rnd [6]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", err
	}
	generated := "node-" + hex.EncodeToString(rnd[:])
	if err := writeIdentityAtomically(idPath, generated); err != nil {
		return "", err
	}
	return generated, nil
}

func writeIdentityAtomically(dstPath, nodeID string) error {
	raw, err := json.MarshalIndent(persistedNodeIdentity{NodeID: nodeID}, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(dstPath), ".node-id-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, wErr := f.Write(append(raw, '\n')); wErr != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return wErr
	}
	if cErr := f.Close(); cErr != nil {
		_ = os.Remove(tmp)
		return cErr
	}
	_ = os.Chmod(tmp, 0o600)
	if rErr := os.Rename(tmp, dstPath); rErr != nil {
		_ = os.Remove(tmp)
		return rErr
	}
	return nil
}
