package node

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"vantaloom.dev/sdk/go/config"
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
	id, damaged, err := readNodeID(idPath)
	if id != "" || err != nil {
		return id, err
	}
	if damaged {
		aside := fmt.Sprintf("%s.corrupt-%d", idPath, time.Now().UnixNano())
		if err := os.Rename(idPath, aside); err != nil {
			return "", fmt.Errorf("node: %s is damaged: %w", idPath, err)
		}
		log.Printf("[node] %s is damaged (kept as %s)", idPath, aside)
	}
	id, _, err = readNodeID(filepath.Join(cfgDir, "loomnet.json"))
	if err != nil {
		return "", err
	}
	if id == "" {
		var rnd [6]byte
		if _, err := rand.Read(rnd[:]); err != nil {
			return "", err
		}
		id = "node-" + hex.EncodeToString(rnd[:])
	}
	raw, err := json.MarshalIndent(persistedNodeIdentity{NodeID: id}, "", "  ")
	if err != nil {
		return "", err
	}
	if err := config.WriteFileAtomic(idPath, append(raw, '\n'), 0o600); err != nil {
		return "", err
	}
	return id, nil
}

// readNodeID returns "" when the file is not there or names no node; damaged tells the two apart. A file that is there
// but cannot be read now is an error: a new ID would make this another machine.
func readNodeID(path string) (id string, damaged bool, err error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	var doc persistedNodeIdentity
	if json.Unmarshal(raw, &doc) != nil || !isValidNodeID(strings.TrimSpace(doc.NodeID)) {
		return "", true, nil
	}
	return strings.TrimSpace(doc.NodeID), false, nil
}
