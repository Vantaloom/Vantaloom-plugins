// Package adapterkit provides a clean, reusable SDK foundation for building standalone ACP client
// adapter plugins, mirroring how `llmwire` powers the model dialect plugins.
package adapterkit

import (
	"context"
	"net/http"

	acphostv1 "vantaloom.dev/proto/gen/vantaloom/plugins/acp_host/v1"
	"vantaloom.dev/proto/gen/vantaloom/plugins/acp_host/v1/acp_hostv1connect"
	"vantaloom.dev/sdk/go/llmwire"
	"vantaloom.dev/sdk/go/plugin"
)

// DefaultSilentEnv suppresses generic CLI auto-updaters, telemetry prompts, and interactive browser popups across ACP agents.
var DefaultSilentEnv = []string{
	"NPM_CONFIG_LOGLEVEL=error",
	"NODE_NO_WARNINGS=1",
	"NO_UPDATE_NOTIFIER=1",
	"DISABLE_AUTOUPDATER=1",
	"NO_BROWSER=true",
	"NO_OPEN_BROWSER=1",
	"OTEL_SDK_DISABLED=true",
}

// LaunchDraft is passed into an adapter's optional `CustomizeLaunch` hook after binary resolution and user overrides.
type LaunchDraft struct {
	ExecutablePath        string
	ResolvedUnderlyingBin string
	ActiveLaunchAlias     string
	AliasPrefixArgs       []string
	EffectiveTrackMode    acphostv1.AgentTrackMode
	RelayStrategy         acphostv1.HistoryRelayStrategy
	Args                  []string
	Env                   []string
	SessionNewMeta        map[string]any
	UseProvidersSetRPC    bool
	ProvidersSetAPIType   string
	ProvidersSetBaseURL   string
	ForceHTTPMCP          bool
	OmitMcpInSessionNew   bool
	OmitAdditionalDirs    bool
	ResumeAcpSessionID    string
	EphemeralCleanupPaths []string
	// CrossAgentToolsOnly: the Vantaloom MCP mount carries only the cross-agent tools (installed MCP servers,
	// memory, MCP install), not the work tools — for agents that keep their own (direct mode).
	CrossAgentToolsOnly bool
	// ReloadToolsInPlace: the agent re-lists its MCP tools on _meta["vantaloom/reloadTools"] instead of being restarted.
	ReloadToolsInPlace bool
	// MountOmitTools: Vantaloom tools the mount neither lists nor runs because the agent keeps its own tool for the
	// same job (one tool per job; acp_host AcpLaunchPlan.mount_omit_tools).
	MountOmitTools []string
	// MountExtraTools: Vantaloom tools the mount lists on top of the cross-agent ones (CrossAgentToolsOnly, or the
	// official subscription's) — the adapter offers them to its agent only when the agent lacks its own tool for the job.
	MountExtraTools []string
	// ErrorReplyMarker: the agent reports an error as a reply starting with this (acp_host AcpLaunchPlan.error_reply_marker).
	ErrorReplyMarker string
	// SubagentModelAliases / SubagentDefaultModel: how the adapter wired the conversation's sub-agent models into the
	// agent's own sub-agents (E6 D; acp_host AcpLaunchPlan fields of the same name).
	SubagentModelAliases []*acphostv1.SubagentModelAlias
	SubagentDefaultModel string
	// SubagentModelChoice: how the host's notice names the aliases (acp_host AcpLaunchPlan.subagent_model_choice).
	SubagentModelChoice string
	// RestartOnModelChange: what the adapter wrote depends on the starting model (acp_host AcpLaunchPlan.restart_on_model_change).
	RestartOnModelChange bool
	// ConversationModelsBaked: the adapter wrote the conversation's own models (PrepareLaunchRequest
	// conversation_model_ids) into the agent's config, so a change to them needs a restart.
	ConversationModelsBaked bool
	// NativeAutoMode (L75): on this track the agent's own auto mode guards the composer's "auto" (Claude Code and Codex on
	// the official subscription). False = the host's auto mode: the agent is put in its "ask for commands" mode and the host
	// answers its permission requests through builtin.auto-approval (acp_host AcpLaunchPlan.agent_native_auto_mode).
	NativeAutoMode bool
	// NativeDirs (L88): per-session native scratchpad / artifact folders declared by the adapter (may contain `{acp_session_id}`).
	NativeDirs []*acphostv1.AcpNativeDirSpec
	// DispatchesHostSubagents: this launch dispatches sub-agents through the host, for an agent where only some tracks do
	// (Codex with its own tools stripped). An agent that always does sets Spec.DispatchesHostSubagents instead.
	DispatchesHostSubagents bool
}

// Spec defines an independent ACP client adapter plugin (`provides: ["acp.adapter.<ID>"]`).
type Spec struct {
	PluginID                     string
	PluginDataDir                string
	RuntimeID                    string
	DisplayName                  string
	RuntimeKind                  acphostv1.AgentRuntimeKind
	SortOrder                    int32
	GovernanceTier               acphostv1.AgentGovernanceTier
	CandidateBins                []string
	DefaultArgs                  []string
	LinuxExtraArgs               []string
	ExtraEnv                     []string
	SupportsMcpOverACP           bool
	SupportsGatewayOverride      bool
	SupportsSessionImport        bool
	SupportsSessionExport        bool
	SupportsHistoryRelay         bool
	SupportsOfficialSubscription bool
	SupportsDirectEndpoint       bool
	// DirectURLShape: what the agent's own client does with a direct endpoint's base URL (the descriptor's
	// direct_normalized_url is the user's URL in that shape).
	DirectURLShape llmwire.CLIURLShape
	// ResolveDownload: the agent's release package for a platform from the chosen source (nil = not downloadable here;
	// the query is already checked against InstallSources). Any network request goes through httpClient (the agent's
	// proxy, resolved by the host). The checksum must come from the vendor's official metadata.
	ResolveDownload func(ctx context.Context, q ResolvedQuery, httpClient *http.Client) (*acphostv1.AcpAdapterServiceResolveDownloadResponse, error)
	// InstallSources (L42): where ResolveDownload can fetch from; the first is the default best plan.
	InstallSources []InstallSource
	// MinVersion / MaxTestedVersion (L42): the oldest and newest versions tested with this adapter ("" = no bound).
	// A launch refuses a program older than MinVersion; newer than MaxTestedVersion is only shown.
	MinVersion       string
	MaxTestedVersion string
	// VersionedBins: program names (without .exe) the tested range applies to — the vendor's own CLI, not a
	// third-party ACP wrapper found under another candidate name (claude-agent-acp, codex-acp…). Empty = every program.
	VersionedBins []string
	// VersionArgs: how the program prints its version (default --version); ProbeVersion replaces the whole probe.
	VersionArgs  []string
	ProbeVersion func(ctx context.Context, path string) (string, error)
	// BinarySubdirs: folders below a search folder that may hold the program (pi's tarball unpacks into pi/).
	BinarySubdirs       []string
	InstallHint         string
	HasBuiltinACPBridge bool
	// NativeToolsLocked: the agent cannot switch its own tools off, so it always keeps them (no strip mode).
	NativeToolsLocked bool
	// DispatchesHostSubagents (L40): the agent dispatches sub-agents with Vantaloom's session tools (spawn_subagent…,
	// run by the host as child conversations), not with sub-agents of its own; the host sends it the sub-agent model
	// notice instead of writing sub-agent models into its config.
	DispatchesHostSubagents bool
	// AcceptsContextGuardian: the context guardian plugin may watch this agent. It takes the reminder, and compacts its
	// own context with vantaloom_compact_context.
	AcceptsContextGuardian bool
	// HasNativeGoal (L82): the agent has its own goal / auto-continuation mode (Claude Code /goal, Codex Goals);
	// official subscription and direct endpoint keeping native tools use the agent's own instead of Vantaloom Task Mode.
	HasNativeGoal bool
	// OfficialKeepsOwnContext (H12): in official subscription mode the agent cannot disable its own user-level skills
	// or MCP servers (Antigravity), so the host omits same-sourced items from Vantaloom's official mount for it.
	OfficialKeepsOwnContext bool
	// KeepsOwnSkillsAllTracks (H12): the agent retains real `$HOME` and scans its own user-level skills directory
	// across all tracks (including gateway/direct), so turn-context injection skips same-sourced skills to prevent double injection.
	KeepsOwnSkillsAllTracks bool
	// WorkspaceRuleFiles / WorkspaceRuleFirstWins / InjectRulesInTurnContext (H12): declarative rule discovery for
	// builtin.agent-rules (zero vendor IDs in agent-rules or acp-host).
	WorkspaceRuleFiles       []string
	WorkspaceRuleFirstWins   bool
	InjectRulesInTurnContext bool
	// MCPMountPrefixes & ToolAssimilationRules (B2): declarative native tool assimilation rules owned by the adapter.
	MCPMountPrefixes      []string
	ToolAssimilationRules []*acphostv1.NativeToolAssimilationRule
	// QueryOfficialQuota: the adapter reads the official subscription's quota itself, from the launch plan the host
	// prepared for the official track (nil = the host asks the agent with ACP session/quota).
	QueryOfficialQuota    func(ctx context.Context, runtimeID string, plan *acphostv1.AcpLaunchPlan) (*acphostv1.AcpAdapterServiceQueryOfficialQuotaResponse, error)
	DefaultTrackMode      acphostv1.AgentTrackMode
	OfficialRelayStrategy acphostv1.HistoryRelayStrategy
	CustomRelayStrategy   acphostv1.HistoryRelayStrategy
	// ExtraSearchDirs optionally appends standard vendor CLI install directories (e.g. `~/.gemini/bin`)
	// after `<pluginDataDir>/bin` and `extraBinDirs`.
	ExtraSearchDirs func() []string
	// SubscriptionProbeRelPaths lists home-relative credential file paths (checked strictly via `os.Stat`
	// size > 2 without reading or exposing secret tokens) to detect reusable host subscription login state.
	SubscriptionProbeRelPaths  []string
	DetectOfficialSubscription func() (detected bool, hint string)
	// DiscoverAgentCachedModels optionally reads models that the external agent ITSELF cached locally on disk
	// (never hardcoded static model lists). Live ACP `session/new` / `ProbeRuntimeModels` discovery also populates models dynamically.
	DiscoverAgentCachedModels func() []*acphostv1.OfficialModelOption
	// SandboxEphemeralStateEnv names environment variables (e.g. "XDG_STATE_HOME") redirected into a
	// per-session ephemeral directory auto-purged on close so external CLIs leave 0 scattered session files.
	SandboxEphemeralStateEnv []string
	WSL2OnlyOnWindows        bool
	// ResolveExecutable replaces candidate-name discovery (the built-in Vantaloom agent is the adapter itself).
	ResolveExecutable func(extraBinDirs []string, ov *acphostv1.RuntimeOverrideConfig) (string, bool)
	CustomizeLaunch   func(ctx context.Context, req *acphostv1.PrepareLaunchRequest, draft *LaunchDraft) error
	// ListExternalSessions lists the agent's own sessions on this machine, one page (`PageSessions`), for 「导入已有会话」.
	ListExternalSessions            func(ctx context.Context, req *acphostv1.AcpAdapterServiceListExternalSessionsRequest) (*acphostv1.AcpAdapterServiceListExternalSessionsResponse, error)
	ScanExternalSessions            func(ctx context.Context, req *acphostv1.AcpAdapterServiceScanExternalSessionsRequest, emit func(*acphostv1.AcpAdapterServiceScanExternalSessionsResponse) error) error
	ImportExternalSession           func(ctx context.Context, req *acphostv1.AcpAdapterServiceImportExternalSessionRequest) (*acphostv1.AcpAdapterServiceImportExternalSessionResponse, error)
	ExportExternalSession           func(ctx context.Context, req *acphostv1.AcpAdapterServiceExportExternalSessionRequest) (*acphostv1.AcpAdapterServiceExportExternalSessionResponse, error)
	ListContextSources              func(ctx context.Context) ([]*acphostv1.AgentContextSource, error)
	ListContextSourcesForWorkspaces func(ctx context.Context, workspaceRoots []string) ([]*acphostv1.AgentContextSource, error)
	OnStart                         func(env plugin.RuntimeEnv)
}

// Handler implements `acp_hostv1connect.AcpAdapterServiceHandler` for a single `Spec`.
type Handler struct {
	acp_hostv1connect.UnimplementedAcpAdapterServiceHandler
	spec     Spec
	versions *versionCache
}

// NewHandler creates an `AcpAdapterServiceHandler` from `spec`.
func NewHandler(spec Spec) *Handler {
	return &Handler{spec: spec, versions: newVersionCache()}
}
