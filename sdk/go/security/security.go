// Package security implements D-15 risk evaluation contracts and a tamper-evident SHA-256 hash-chain
// audit log resilient to torn writes (crash/kill -9 mid-append).
package security

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

var (
	ErrAuditChainTampered = errors.New("security: audit hash chain integrity check failed")
)

// RiskLevel classifies side-effect severity for unified D-15 policy gating.
type RiskLevel string

const (
	RiskReadOnly        RiskLevel = "read_only"
	RiskWorkspaceWrite  RiskLevel = "workspace_write"
	RiskExternalNetwork RiskLevel = "external_network"
	RiskSystemExec      RiskLevel = "system_exec"
	RiskDestructive     RiskLevel = "destructive"
)

// Decision represents the outcome of evaluating an action against active security policy.
type Decision string

const (
	DecisionAllow     Decision = "allow"
	DecisionAskOnce   Decision = "ask_once"
	DecisionAskAlways Decision = "ask_always"
	DecisionDeny      Decision = "deny"
)

// ActionProposal describes a side-effecting operation before execution.
type ActionProposal struct {
	PluginID   string    `json:"pluginId"`
	SessionID  string    `json:"sessionId,omitempty"`
	NodeID     string    `json:"nodeId"`
	ToolName   string    `json:"toolName"`
	Risk       RiskLevel `json:"risk"`
	TargetPath string    `json:"targetPath,omitempty"`
	Summary    string    `json:"summary"`
}

// AuditRecord is a single immutable entry in the SHA-256 hash-chained audit ledger.
type AuditRecord struct {
	Seq        uint64    `json:"seq"`
	UnixMs     int64     `json:"unixMs"`
	PluginID   string    `json:"pluginId"`
	SessionID  string    `json:"sessionId,omitempty"`
	NodeID     string    `json:"nodeId"`
	Action     string    `json:"action"`
	Risk       RiskLevel `json:"risk"`
	Decision   Decision  `json:"decision"`
	PrevHash   string    `json:"prevHash"`
	EntryHash  string    `json:"entryHash"`
	DetailJSON string    `json:"detailJson,omitempty"`
}

const genesisHash = "0000000000000000000000000000000000000000000000000000000000000000"

func computeEntryHash(r AuditRecord) string {
	h := sha256.New()
	h.Write([]byte(strconv.FormatUint(r.Seq, 10)))
	h.Write([]byte{'|'})
	h.Write([]byte(strconv.FormatInt(r.UnixMs, 10)))
	h.Write([]byte{'|'})
	h.Write([]byte(r.PluginID))
	h.Write([]byte{'|'})
	h.Write([]byte(r.SessionID))
	h.Write([]byte{'|'})
	h.Write([]byte(r.NodeID))
	h.Write([]byte{'|'})
	h.Write([]byte(r.Action))
	h.Write([]byte{'|'})
	h.Write([]byte(r.Risk))
	h.Write([]byte{'|'})
	h.Write([]byte(r.Decision))
	h.Write([]byte{'|'})
	h.Write([]byte(r.PrevHash))
	h.Write([]byte{'|'})
	h.Write([]byte(r.DetailJSON))
	sum := h.Sum(nil)
	return hex.EncodeToString(sum)
}

// AuditLedger appends and verifies hash-chained NDJSON audit records on disk.
// Automatically truncates incomplete trailing torn lines left by sudden power loss / SIGKILL.
type AuditLedger struct {
	mu       sync.Mutex
	path     string
	file     *os.File
	lastSeq  uint64
	lastHash string
}

// OpenAuditLedger opens or creates the append-only audit ledger at path, verifying all committed lines
// and healing an unterminated trailing torn write if present.
func OpenAuditLedger(path string) (*AuditLedger, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}

	raw, err := io.ReadAll(f)
	if err != nil {
		_ = f.Close()
		return nil, err
	}

	// If file does not end with '\n', truncate trailing torn partial write left by crash!
	validLen := len(raw)
	if validLen > 0 && raw[validLen-1] != '\n' {
		lastNL := bytes.LastIndexByte(raw, '\n')
		if lastNL < 0 {
			validLen = 0
		} else {
			validLen = lastNL + 1
		}
		if err := f.Truncate(int64(validLen)); err != nil {
			_ = f.Close()
			return nil, err
		}
		raw = raw[:validLen]
	}

	seq, prevHash, err := verifyBytes(raw)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if _, err := f.Seek(int64(validLen), io.SeekStart); err != nil {
		_ = f.Close()
		return nil, err
	}

	return &AuditLedger{
		path:     path,
		file:     f,
		lastSeq:  seq,
		lastHash: prevHash,
	}, nil
}

// Append writes a new cryptographically chained AuditRecord and syncs it to disk.
func (l *AuditLedger) Append(rec AuditRecord) (AuditRecord, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	rec.Seq = l.lastSeq + 1
	if rec.UnixMs == 0 {
		rec.UnixMs = time.Now().UnixMilli()
	}
	rec.PrevHash = l.lastHash
	rec.EntryHash = computeEntryHash(rec)

	line, err := json.Marshal(rec)
	if err != nil {
		return AuditRecord{}, err
	}
	line = append(line, '\n')

	end, err := l.file.Seek(0, io.SeekEnd)
	if err != nil {
		return AuditRecord{}, err
	}
	if _, err = l.file.Write(line); err == nil {
		err = l.file.Sync()
	}
	if err != nil { // A full disk leaves half a line, and the next record behind it would break the chain.
		_, seekErr := l.file.Seek(end, io.SeekStart)
		return AuditRecord{}, errors.Join(err, l.file.Truncate(end), seekErr)
	}

	l.lastSeq = rec.Seq
	l.lastHash = rec.EntryHash
	return rec, nil
}

// VerifyFile reads path from disk and validates every sequence number, PrevHash link, and SHA-256 EntryHash.
func VerifyFile(path string) (uint64, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	seq, _, err := verifyBytes(raw)
	return seq, err
}

func verifyBytes(raw []byte) (uint64, string, error) {
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	var expectedSeq uint64 = 0
	prevHash := genesisHash

	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		expectedSeq++
		var rec AuditRecord
		if err := json.Unmarshal(line, &rec); err != nil {
			return 0, "", fmt.Errorf("%w: seq %d invalid JSON: %v", ErrAuditChainTampered, expectedSeq, err)
		}
		if rec.Seq != expectedSeq {
			return 0, "", fmt.Errorf("%w: expected seq %d, got %d", ErrAuditChainTampered, expectedSeq, rec.Seq)
		}
		if rec.PrevHash != prevHash {
			return 0, "", fmt.Errorf("%w: seq %d prevHash mismatch", ErrAuditChainTampered, expectedSeq)
		}
		actual := computeEntryHash(rec)
		if rec.EntryHash != actual {
			return 0, "", fmt.Errorf("%w: seq %d entryHash mismatch", ErrAuditChainTampered, expectedSeq)
		}
		prevHash = rec.EntryHash
	}
	if err := scanner.Err(); err != nil {
		return 0, "", fmt.Errorf("%w: %v", ErrAuditChainTampered, err)
	}
	return expectedSeq, prevHash, nil
}

func (l *AuditLedger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}
