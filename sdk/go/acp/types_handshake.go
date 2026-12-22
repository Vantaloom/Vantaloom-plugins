package acp

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// ProtocolVersion handles both ACP v1 integer versions (`0`, `1`) and ACP v2 SemVer strings (`"2.0.0-alpha.8"`).
type ProtocolVersion struct {
	RawString string
	Numeric   int
}

func V1ProtocolVersion() ProtocolVersion {
	return ProtocolVersion{Numeric: 1}
}

func V2ProtocolVersion(ver string) ProtocolVersion {
	if strings.TrimSpace(ver) == "" {
		ver = "2.0.0"
	}
	return ProtocolVersion{RawString: ver, Numeric: 2}
}

func (v ProtocolVersion) IsV2() bool {
	return v.Numeric >= 2 || strings.HasPrefix(v.RawString, "2.")
}

func (v ProtocolVersion) String() string {
	if v.RawString != "" {
		return v.RawString
	}
	if v.Numeric <= 0 {
		return "1"
	}
	return strconv.Itoa(v.Numeric)
}

func (v ProtocolVersion) MarshalJSON() ([]byte, error) {
	if v.RawString != "" {
		return json.Marshal(v.RawString)
	}
	n := v.Numeric
	if n <= 0 {
		n = 1
	}
	return json.Marshal(n)
}

func (v *ProtocolVersion) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		v.Numeric = 1
		v.RawString = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		v.RawString = s
		if strings.HasPrefix(s, "2.") || s == "2" {
			v.Numeric = 2
		} else if n, err := strconv.Atoi(s); err == nil {
			if n == 0 {
				n = 1
			}
			v.Numeric = n
		} else {
			v.Numeric = 1
		}
		return nil
	}
	var n int
	if err := json.Unmarshal(trimmed, &n); err != nil {
		return err
	}
	if n == 0 {
		n = 1
	}
	v.Numeric = n
	v.RawString = ""
	return nil
}

// PeerInfo identifies a client or agent during `initialize`.
type PeerInfo struct {
	Name    string `json:"name"`
	Title   string `json:"title,omitempty"`
	Version string `json:"version"`
}

// FsCapabilities advertises ACP v1 client file delegation capabilities.
type FsCapabilities struct {
	ReadTextFile  bool `json:"readTextFile,omitempty"`
	WriteTextFile bool `json:"writeTextFile,omitempty"`
}

// ClientCapabilities advertises Vantaloom's host capabilities during `initialize`.
type ClientCapabilities struct {
	Fs          *FsCapabilities `json:"fs,omitempty"`
	Terminal    bool            `json:"terminal,omitempty"`
	Subagents   map[string]any  `json:"subagents,omitempty"`
	Elicitation map[string]any  `json:"elicitation,omitempty"`
	Auth        map[string]any  `json:"auth,omitempty"`
	Session     map[string]any  `json:"session,omitempty"`
	Meta        map[string]any  `json:"_meta,omitempty"`
}

// DefaultV1ClientCapabilities constructs standard ACP v1 host capabilities including
// `fs`, `terminal`, `subagents`, and `_meta.terminal_output: true`.
// It answers `elicitation/create` in form mode (agent questions) and the Vantaloom inbox extension.
func DefaultV1ClientCapabilities() *ClientCapabilities {
	return &ClientCapabilities{
		Fs: &FsCapabilities{
			ReadTextFile:  true,
			WriteTextFile: true,
		},
		Terminal:    true,
		Subagents:   map[string]any{},
		Elicitation: map[string]any{"form": map[string]any{}},
		Auth: map[string]any{
			"terminal": true,
			"_meta":    map[string]any{"gateway": true},
		},
		Session: map[string]any{
			"configOptions": map[string]any{"boolean": map[string]any{}},
		},
		Meta: map[string]any{
			"terminal_output": true,
			"terminal-auth":   true,
			ClientMetaInbox:   true,
		},
	}
}

// InitializeParams is sent from Client -> Agent.
type InitializeParams struct {
	ProtocolVersion    ProtocolVersion     `json:"protocolVersion"`
	ClientInfo         PeerInfo            `json:"clientInfo"`
	ClientCapabilities *ClientCapabilities `json:"clientCapabilities,omitempty"`
	Capabilities       map[string]any      `json:"capabilities,omitempty"` // v2 field
}

// McpCapabilities describes which MCP transport types an ACP agent supports.
type McpCapabilities struct {
	HTTP bool `json:"http,omitempty"`
	SSE  bool `json:"sse,omitempty"`
	ACP  bool `json:"acp,omitempty"`
}

// PromptCapabilities describes multimodal & context capabilities on `session/prompt`.
type PromptCapabilities struct {
	Image           bool `json:"image,omitempty"`
	Audio           bool `json:"audio,omitempty"`
	EmbeddedContext bool `json:"embeddedContext,omitempty"`
}

// AuthMethod describes a supported authentication mechanism returned by `initialize`.
type AuthMethod struct {
	ID          string         `json:"id"`
	Name        string         `json:"name,omitempty"`
	Description string         `json:"description,omitempty"`
	Meta        map[string]any `json:"_meta,omitempty"`
}

// AgentCapabilities captures both ACP v1 `agentCapabilities` and v2 `capabilities`.
type AgentCapabilities struct {
	LoadSession         bool                `json:"loadSession,omitempty"`
	PromptCapabilities  *PromptCapabilities `json:"promptCapabilities,omitempty"`
	McpCapabilities     *McpCapabilities    `json:"mcpCapabilities,omitempty"`
	Providers           json.RawMessage     `json:"providers,omitempty"`
	SessionCapabilities map[string]any      `json:"sessionCapabilities,omitempty"`
	Session             map[string]any      `json:"session,omitempty"` // v2 nested session capabilities
	Meta                map[string]any      `json:"_meta,omitempty"`
}

// SupportsMcpOverACP reports whether the agent explicitly advertises `MCP-over-ACP` (`type: "acp"`).
func (c *AgentCapabilities) SupportsMcpOverACP() bool {
	if c == nil {
		return false
	}
	if c.McpCapabilities != nil && c.McpCapabilities.ACP {
		return true
	}
	if c.Session != nil {
		if mcpMap, ok := c.Session["mcp"].(map[string]any); ok {
			if _, hasACP := mcpMap["acp"]; hasACP {
				return true
			}
		}
	}
	return false
}

// SupportsHTTPMCP reports whether the agent advertises HTTP MCP (`type: "http"`).
func (c *AgentCapabilities) SupportsHTTPMCP() bool {
	if c == nil {
		return false
	}
	if c.McpCapabilities != nil && c.McpCapabilities.HTTP {
		return true
	}
	if c.Session != nil {
		if mcpMap, ok := c.Session["mcp"].(map[string]any); ok {
			if _, hasHTTP := mcpMap["http"]; hasHTTP {
				return true
			}
		}
	}
	return false
}

// SupportsProvidersSet reports whether the agent advertises `providers/set` LLM gateway redirection.
func (c *AgentCapabilities) SupportsProvidersSet() bool {
	if c == nil {
		return false
	}
	return len(bytes.TrimSpace(c.Providers)) > 0 && !bytes.Equal(bytes.TrimSpace(c.Providers), []byte("null"))
}

// SupportsAdditionalDirectories reports whether the agent explicitly advertises `additionalDirectories`
// (W-07: MiniMax Code crashes with -32602 if non-empty `additionalDirectories` is passed without support!).
func (c *AgentCapabilities) SupportsAdditionalDirectories() bool {
	if c == nil {
		return false
	}
	if c.SessionCapabilities != nil {
		if _, ok := c.SessionCapabilities["additionalDirectories"]; ok {
			return true
		}
	}
	if c.Session != nil {
		if _, ok := c.Session["additionalDirectories"]; ok {
			return true
		}
	}
	return false
}

// SupportsRollback reports whether the agent advertises native `session/rollback` support.
func (c *AgentCapabilities) SupportsRollback() bool {
	if c == nil {
		return false
	}
	if c.SessionCapabilities != nil {
		if _, ok := c.SessionCapabilities["rollback"]; ok {
			return true
		}
	}
	if c.Session != nil {
		if _, ok := c.Session["rollback"]; ok {
			return true
		}
	}
	return false
}

// InitializeResult is returned from Agent -> Client.
type InitializeResult struct {
	ProtocolVersion   ProtocolVersion    `json:"protocolVersion"`
	AgentInfo         PeerInfo           `json:"agentInfo"`
	AgentCapabilities *AgentCapabilities `json:"agentCapabilities,omitempty"`
	Capabilities      *AgentCapabilities `json:"capabilities,omitempty"` // v2 alias
	AuthMethods       []AuthMethod       `json:"authMethods,omitempty"`
}

func (r *InitializeResult) EffectiveCapabilities() *AgentCapabilities {
	if r == nil {
		return &AgentCapabilities{}
	}
	if r.AgentCapabilities != nil {
		return r.AgentCapabilities
	}
	if r.Capabilities != nil {
		return r.Capabilities
	}
	return &AgentCapabilities{}
}

// ProviderSlot describes an overridable LLM slot from `providers/list`.
type ProviderSlot struct {
	ProviderID string   `json:"providerId"`
	Supported  []string `json:"supported"`
	Required   bool     `json:"required,omitempty"`
}

type ProvidersListResult struct {
	Providers []ProviderSlot `json:"providers"`
}

type ProviderSetParams struct {
	ProviderID string            `json:"providerId"`
	APIType    string            `json:"apiType"` // "anthropic" | "openai"
	BaseURL    string            `json:"baseUrl"`
	Headers    map[string]string `json:"headers,omitempty"`
}

type ProviderDisableParams struct {
	ProviderID string `json:"providerId"`
}

// HttpHeaderKV is the ACP standard `{ name, value }` header tuple for HTTP MCP servers.
type HttpHeaderKV struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// EnvVarKV is the ACP standard `{ name, value }` env tuple for stdio MCP servers.
type EnvVarKV struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// McpServerSpec represents a server entry in `session/new.mcpServers`.
// Note: When Type == "stdio", ACP v1 encodes stdio servers WITHOUT a `"type"` discriminator by default
// or with `"type": "stdio"` in v2; MarshalJSON handles exact spec compliance!
type McpServerSpec struct {
	Type     string         `json:"type,omitempty"` // "acp" | "http" | "stdio"
	Name     string         `json:"name"`
	ServerID string         `json:"serverId,omitempty"` // for type == "acp"
	URL      string         `json:"url,omitempty"`      // for type == "http"
	Headers  []HttpHeaderKV `json:"headers,omitempty"`  // for type == "http"
	Command  string         `json:"command,omitempty"`  // for stdio
	Args     []string       `json:"args,omitempty"`     // for stdio
	Env      []EnvVarKV     `json:"env,omitempty"`      // for stdio
}
