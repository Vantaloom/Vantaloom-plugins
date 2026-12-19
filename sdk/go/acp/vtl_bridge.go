package acp

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// HeaderVtlFSMetaB64 carries base64-encoded UTF-8 JSON metadata (`VtlFSWriteMeta`) on streaming `POST /vtl/v1/fs/write`.
const HeaderVtlFSMetaB64 = "X-Vtl-Fs-Meta-B64"

// VtlInvokeRequest is sent by the `vtl` companion CLI to `POST /vtl/v1/invoke`.
type VtlInvokeRequest struct {
	ToolName  string          `json:"toolName"`
	Arguments json.RawMessage `json:"arguments"`
}

// VtlFileChange describes a unified file diff returned by a `vtl` invocation.
type VtlFileChange struct {
	Path        string `json:"path"`
	NodeID      string `json:"nodeId,omitempty"`
	Kind        string `json:"kind,omitempty"`
	UnifiedDiff string `json:"unifiedDiff,omitempty"`
	Additions   uint32 `json:"additions,omitempty"`
	Deletions   uint32 `json:"deletions,omitempty"`
	MutationID  string `json:"mutationId,omitempty"`
}

// VtlInvokeResponse is returned by `POST /vtl/v1/invoke`.
type VtlInvokeResponse struct {
	ContentText string          `json:"contentText"`
	IsError     bool            `json:"isError,omitempty"`
	Changes     []VtlFileChange `json:"changes,omitempty"`
}

// VtlMachineMount describes one workspace mount on a machine visible to `vtl machine list`.
type VtlMachineMount struct {
	Path     string `json:"path"`
	Label    string `json:"label,omitempty"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

// VtlMachineInfo describes one authorized machine returned by `POST /vtl/v1/whoami`.
type VtlMachineInfo struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	OS     string            `json:"os"`
	Shell  string            `json:"shell"`
	Online bool              `json:"online"`
	IsSelf bool              `json:"isSelf,omitempty"`
	Mounts []VtlMachineMount `json:"mounts,omitempty"`
}

// VtlWhoamiResponse is returned by `POST /vtl/v1/whoami`.
type VtlWhoamiResponse struct {
	ConversationID     string           `json:"conversationId"`
	MachineID          string           `json:"machineId"`
	OS                 string           `json:"os"`
	AccessibleMachines []string         `json:"accessibleMachines"`
	Machines           []VtlMachineInfo `json:"machines"`
}

// VtlFSEntry represents one raw filesystem entry returned by `/vtl/v1/fs/stat` or `/vtl/v1/fs/ls`.
type VtlFSEntry struct {
	Name          string `json:"name"`
	RelPath       string `json:"relPath,omitempty"`
	AbsPath       string `json:"absPath"`
	Type          string `json:"type"` // "file" | "directory" | "symlink"
	TargetKind    string `json:"targetKind,omitempty"`
	SizeBytes     uint64 `json:"sizeBytes"`
	Mode          uint32 `json:"mode"`
	MtimeUnixMs   int64  `json:"mtimeUnixMs"`
	IsSymlink     bool   `json:"isSymlink,omitempty"`
	SymlinkTarget string `json:"symlinkTarget,omitempty"`
}

// VtlFSStatRequest is sent to `POST /vtl/v1/fs/stat`.
type VtlFSStatRequest struct {
	Machine       string `json:"machine,omitempty"`
	Path          string `json:"path"`
	ComputeSHA256 bool   `json:"computeSha256,omitempty"`
}

// VtlFSStatResponse is returned by `POST /vtl/v1/fs/stat`.
type VtlFSStatResponse struct {
	Exists    bool        `json:"exists"`
	Entry     *VtlFSEntry `json:"entry,omitempty"`
	SHA256Hex string      `json:"sha256Hex,omitempty"`
}

// VtlFSLsRequest is sent to `POST /vtl/v1/fs/ls`.
type VtlFSLsRequest struct {
	Machine    string `json:"machine,omitempty"`
	Path       string `json:"path,omitempty"`
	Recursive  bool   `json:"recursive,omitempty"`
	MaxEntries uint32 `json:"maxEntries,omitempty"`
}

// VtlFSLsResponse is returned by `POST /vtl/v1/fs/ls`.
type VtlFSLsResponse struct {
	AbsPath   string       `json:"absPath"`
	Truncated bool         `json:"truncated,omitempty"`
	Entries   []VtlFSEntry `json:"entries"`
}

// VtlFSReadRequest is sent to `POST /vtl/v1/fs/read` (which streams raw binary bytes back).
type VtlFSReadRequest struct {
	Machine  string `json:"machine,omitempty"`
	Path     string `json:"path"`
	Offset   uint64 `json:"offset,omitempty"`
	MaxBytes uint64 `json:"maxBytes,omitempty"`
}

// VtlFSWriteMeta is encoded in `HeaderVtlFSMetaB64` on streaming `POST /vtl/v1/fs/write`.
type VtlFSWriteMeta struct {
	Machine           string `json:"machine,omitempty"`
	Path              string `json:"path"`
	Mode              uint32 `json:"mode,omitempty"`
	ExpectedSizeBytes uint64 `json:"expectedSizeBytes,omitempty"`
	ExpectedSHA256Hex string `json:"expectedSha256Hex,omitempty"`
}

// VtlFSWriteResponse is returned by `POST /vtl/v1/fs/write`.
type VtlFSWriteResponse struct {
	ContentText string          `json:"contentText"`
	AbsPath     string          `json:"absPath,omitempty"`
	SizeBytes   uint64          `json:"sizeBytes"`
	SHA256Hex   string          `json:"sha256Hex,omitempty"`
	IsError     bool            `json:"isError,omitempty"`
	Changes     []VtlFileChange `json:"changes,omitempty"`
}

// VtlHandler processes authenticated `/vtl/v1/invoke` and `/vtl/v1/whoami` loopback requests.
type VtlHandler interface {
	InvokeVtl(ctx context.Context, tc ToolCallContext, req VtlInvokeRequest) (VtlInvokeResponse, error)
	WhoamiVtl(ctx context.Context, tc ToolCallContext) (VtlWhoamiResponse, error)
}

// VtlFSHandler optionally extends `VtlHandler` with binary-clean `/vtl/v1/fs/{stat,ls,read,write}` streaming endpoints.
type VtlFSHandler interface {
	StatVtlFS(ctx context.Context, tc ToolCallContext, req VtlFSStatRequest) (VtlFSStatResponse, error)
	ListVtlFS(ctx context.Context, tc ToolCallContext, req VtlFSLsRequest) (VtlFSLsResponse, error)
	StreamReadVtlFS(ctx context.Context, tc ToolCallContext, req VtlFSReadRequest, w http.ResponseWriter) error
	StreamWriteVtlFS(ctx context.Context, tc ToolCallContext, meta VtlFSWriteMeta, body io.Reader) (VtlFSWriteResponse, error)
}

func extractBearerToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) < 7 || !strings.EqualFold(auth[:7], "Bearer ") {
		return ""
	}
	return strings.TrimSpace(auth[7:])
}

func (b *MCPBridge) lookupBindingByTokenLocked(token string) (mcpBinding, bool) {
	if token == "" {
		return mcpBinding{}, false
	}
	binding, ok := b.byTokenHash[token]
	if !ok || binding == nil {
		return mcpBinding{}, false
	}
	if len(token) != len(binding.BearerToken) || subtle.ConstantTimeCompare([]byte(token), []byte(binding.BearerToken)) != 1 {
		return mcpBinding{}, false
	}
	return *binding, true
}

func (b *MCPBridge) authenticateVtl(r *http.Request) (mcpBinding, VtlHandler, bool) {
	token := extractBearerToken(r)
	b.mu.RLock()
	defer b.mu.RUnlock()
	binding, ok := b.lookupBindingByTokenLocked(token)
	if !ok || b.vtlHandler == nil {
		return mcpBinding{}, nil, false
	}
	return binding, b.vtlHandler, true
}

func vtlToolContext(binding mcpBinding) ToolCallContext {
	return ToolCallContext{
		ServerID:       binding.ServerID,
		ConversationID: binding.ConversationID,
		ACPSessionID:   binding.ACPSessionID,
		NodeID:         binding.NodeID,
	}
}

func (b *MCPBridge) requireVtlPost(w http.ResponseWriter, r *http.Request) (mcpBinding, VtlHandler, bool) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return mcpBinding{}, nil, false
	}
	binding, handler, ok := b.authenticateVtl(r)
	if !ok {
		http.Error(w, "unauthorized vtl session token", http.StatusUnauthorized)
		return mcpBinding{}, nil, false
	}
	return binding, handler, true
}

func (b *MCPBridge) handleVtlInvoke(w http.ResponseWriter, r *http.Request) {
	binding, handler, ok := b.requireVtlPost(w, r)
	if !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 16*1024*1024))
	if err != nil {
		http.Error(w, "failed reading body", http.StatusBadRequest)
		return
	}
	var req VtlInvokeRequest
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.ToolName) == "" {
		http.Error(w, "invalid vtl invoke payload: toolName is required", http.StatusBadRequest)
		return
	}
	res, invErr := handler.InvokeVtl(r.Context(), vtlToolContext(binding), req)
	if invErr != nil {
		res = VtlInvokeResponse{ContentText: invErr.Error(), IsError: true}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(res)
}

func (b *MCPBridge) handleVtlWhoami(w http.ResponseWriter, r *http.Request) {
	binding, handler, ok := b.requireVtlPost(w, r)
	if !ok {
		return
	}
	res, err := handler.WhoamiVtl(r.Context(), vtlToolContext(binding))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(res)
}

func (b *MCPBridge) handleVtlFSStat(w http.ResponseWriter, r *http.Request) {
	binding, handler, ok := b.requireVtlPost(w, r)
	if !ok {
		return
	}
	fsHandler, ok := handler.(VtlFSHandler)
	if !ok {
		http.Error(w, "vtl fs loopback unsupported", http.StatusNotImplemented)
		return
	}
	var req VtlFSStatRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil || strings.TrimSpace(req.Path) == "" {
		http.Error(w, "invalid vtl fs stat request: path is required", http.StatusBadRequest)
		return
	}
	res, err := fsHandler.StatVtlFS(r.Context(), vtlToolContext(binding), req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(res)
}

func (b *MCPBridge) handleVtlFSLs(w http.ResponseWriter, r *http.Request) {
	binding, handler, ok := b.requireVtlPost(w, r)
	if !ok {
		return
	}
	fsHandler, ok := handler.(VtlFSHandler)
	if !ok {
		http.Error(w, "vtl fs loopback unsupported", http.StatusNotImplemented)
		return
	}
	var req VtlFSLsRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid vtl fs ls request", http.StatusBadRequest)
		return
	}
	res, err := fsHandler.ListVtlFS(r.Context(), vtlToolContext(binding), req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(res)
}

func (b *MCPBridge) handleVtlFSRead(w http.ResponseWriter, r *http.Request) {
	binding, handler, ok := b.requireVtlPost(w, r)
	if !ok {
		return
	}
	fsHandler, ok := handler.(VtlFSHandler)
	if !ok {
		http.Error(w, "vtl fs loopback unsupported", http.StatusNotImplemented)
		return
	}
	var req VtlFSReadRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil || strings.TrimSpace(req.Path) == "" {
		http.Error(w, "invalid vtl fs read request: path is required", http.StatusBadRequest)
		return
	}
	if err := fsHandler.StreamReadVtlFS(r.Context(), vtlToolContext(binding), req, w); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func (b *MCPBridge) handleVtlFSWrite(w http.ResponseWriter, r *http.Request) {
	binding, handler, ok := b.requireVtlPost(w, r)
	if !ok {
		return
	}
	fsHandler, ok := handler.(VtlFSHandler)
	if !ok {
		http.Error(w, "vtl fs loopback unsupported", http.StatusNotImplemented)
		return
	}
	rawMetaB64 := strings.TrimSpace(r.Header.Get(HeaderVtlFSMetaB64))
	metaBytes, err := base64.StdEncoding.DecodeString(rawMetaB64)
	if err != nil || len(metaBytes) == 0 {
		http.Error(w, "missing or malformed X-Vtl-Fs-Meta-B64 header", http.StatusBadRequest)
		return
	}
	var meta VtlFSWriteMeta
	if err := json.Unmarshal(metaBytes, &meta); err != nil || strings.TrimSpace(meta.Path) == "" {
		http.Error(w, "invalid vtl fs write metadata: path is required", http.StatusBadRequest)
		return
	}
	res, wErr := fsHandler.StreamWriteVtlFS(r.Context(), vtlToolContext(binding), meta, r.Body)
	if wErr != nil {
		res = VtlFSWriteResponse{ContentText: wErr.Error(), IsError: true}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(res)
}
