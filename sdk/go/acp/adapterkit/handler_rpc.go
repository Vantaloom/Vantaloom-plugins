package adapterkit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"

	acphostv1 "vantaloom.dev/proto/gen/vantaloom/plugins/acp_host/v1"
	"vantaloom.dev/sdk/go/llmwire"
)

func (h *Handler) DescribeAdapter(
	_ context.Context,
	req *connect.Request[acphostv1.DescribeAdapterRequest],
) (*connect.Response[acphostv1.DescribeAdapterResponse], error) {
	ov := req.Msg.GetUserOverride()
	subDetected, subHint := h.detectOfficialSubscription()
	defaultTrack := h.resolveDefaultTrackMode(ov, subDetected)
	isDerivedStandalone := ov != nil && strings.TrimSpace(ov.GetBaseRuntimeId()) != ""
	res := h.resolveBinary(req.Msg.GetExtraBinDirs(), ov, isDerivedStandalone)
	if !res.installed && res.aliasResolved {
		res = h.resolveBinary(req.Msg.GetExtraBinDirs(), ov, true)
	}
	resolved, installed, activeAlias, aliasResolved := res.path, res.installed, res.activeAlias, res.aliasResolved
	// L42: the version and the tested range belong to the vendor's own program, not to a third-party ACP wrapper or
	// an alias wrapping another command.
	installedVersion, minVersion, maxTested := "", "", ""
	if installed && len(res.prefixArgs) == 0 && h.versioned(resolved) {
		installedVersion = h.describeVersion(resolved, 1500*time.Millisecond)
		minVersion, maxTested = h.spec.MinVersion, h.spec.MaxTestedVersion
	}

	name := h.spec.DisplayName
	tier := h.spec.GovernanceTier
	sortOrder := h.spec.SortOrder
	hasOverride := false
	if ov != nil && ov.GetRuntimeId() != "" {
		hasOverride = true
		if strings.TrimSpace(ov.GetDisplayName()) != "" {
			name = strings.TrimSpace(ov.GetDisplayName())
		}
		if ov.GetGovernanceTier() != acphostv1.AgentGovernanceTier_AGENT_GOVERNANCE_TIER_UNSPECIFIED {
			tier = ov.GetGovernanceTier()
		}
		if ov.SortOrder != nil {
			sortOrder = ov.GetSortOrder()
		}
	}

	kind := h.spec.RuntimeKind
	if kind == acphostv1.AgentRuntimeKind_AGENT_RUNTIME_KIND_UNSPECIFIED {
		kind = acphostv1.AgentRuntimeKind_AGENT_RUNTIME_KIND_ACP
	}

	supportsRelay := h.spec.SupportsHistoryRelay || h.spec.SupportsOfficialSubscription

	return connect.NewResponse(&acphostv1.DescribeAdapterResponse{
		Runtime: &acphostv1.AgentRuntimeDescriptor{
			Id:                           h.spec.RuntimeID,
			Name:                         name,
			Kind:                         kind,
			Installed:                    installed,
			GovernanceTier:               tier,
			ResolvedPath:                 resolved,
			SupportsMcpOverAcp:           h.spec.SupportsMcpOverACP,
			SupportsGatewayOverride:      h.spec.SupportsGatewayOverride,
			Os:                           runtime.GOOS + "/" + runtime.GOARCH,
			AdapterPluginId:              h.spec.PluginID,
			HasUserOverride:              hasOverride,
			SortOrder:                    sortOrder,
			SupportsSessionImport:        h.spec.SupportsSessionImport,
			SupportsSessionExport:        h.spec.SupportsSessionExport,
			SupportsHistoryRelay:         supportsRelay,
			SupportsOfficialSubscription: h.spec.SupportsOfficialSubscription,
			OfficialSubscriptionDetected: subDetected,
			OfficialAuthHint:             subHint,
			DefaultTrackMode:             defaultTrack,
			ActiveLaunchAlias:            activeAlias,
			AliasResolved:                aliasResolved,
			OfficialModels:               h.resolveOfficialModels(),
			HasBuiltinAcpBridge:          h.spec.HasBuiltinACPBridge,
			NativeToolsLocked:            h.spec.NativeToolsLocked,
			DispatchesHostSubagents:      h.spec.DispatchesHostSubagents,
			AcceptsContextGuardian:       h.spec.AcceptsContextGuardian,
			HasNativeGoal:                h.spec.HasNativeGoal,
			QuotaFromAdapter:             h.spec.QueryOfficialQuota != nil,
			SupportsDirectEndpoint:       h.spec.SupportsDirectEndpoint || h.spec.SupportsGatewayOverride,
			Downloadable:                 h.spec.ResolveDownload != nil,
			DirectNormalizedUrl:          llmwire.NormalizeCLIBaseURL(ov.GetDirectBaseUrl(), h.spec.DirectURLShape),
			InstallHint:                  h.spec.InstallHint,
			ContextSyncDisabled:          ov.GetDisableContextSync(),
			OfficialKeepsOwnContext:      h.spec.OfficialKeepsOwnContext,
			KeepsOwnSkillsAllTracks:      h.spec.KeepsOwnSkillsAllTracks,
			WorkspaceRuleFiles:           slices.Clone(h.spec.WorkspaceRuleFiles),
			WorkspaceRuleFirstWins:       h.spec.WorkspaceRuleFirstWins,
			InjectRulesInTurnContext:     h.spec.InjectRulesInTurnContext,
			McpMountPrefixes:             slices.Clone(h.spec.MCPMountPrefixes),
			ToolAssimilationRules:        cloneToolAssimilationRules(h.spec.ToolAssimilationRules),
			InstalledVersion:             installedVersion,
			MinVersion:                   minVersion,
			MaxTestedVersion:             maxTested,
			InstallSources:               h.installSources(),
			BinaryOrigin:                 res.origin,
		},
	}), nil
}

// installSources: only an adapter that can resolve a download offers sources.
func (h *Handler) installSources() []*acphostv1.AgentInstallSource {
	if h.spec.ResolveDownload == nil {
		return nil
	}
	return installSourcesProto(h.spec.InstallSources)
}

func cloneToolAssimilationRules(in []*acphostv1.NativeToolAssimilationRule) []*acphostv1.NativeToolAssimilationRule {
	if len(in) == 0 {
		return nil
	}
	out := make([]*acphostv1.NativeToolAssimilationRule, 0, len(in))
	for _, r := range in {
		if r == nil {
			continue
		}
		out = append(out, &acphostv1.NativeToolAssimilationRule{
			NativeNames:      slices.Clone(r.GetNativeNames()),
			FlowKind:         r.GetFlowKind(),
			ActionLabel:      r.GetActionLabel(),
			AcpKind:          r.GetAcpKind(),
			CanonicalTool:    r.GetCanonicalTool(),
			Trait:            r.GetTrait(),
			SubagentDispatch: r.GetSubagentDispatch(),
		})
	}
	return out
}

func (h *Handler) PrepareLaunch(
	ctx context.Context,
	req *connect.Request[acphostv1.PrepareLaunchRequest],
) (*connect.Response[acphostv1.PrepareLaunchResponse], error) {
	origMsg := req.Msg
	ov := origMsg.GetUserOverride()
	if ov != nil && ov.GetDisabled() {
		return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("acp adapter %q is disabled by user override", h.spec.RuntimeID))
	}

	subDetected, _ := h.detectOfficialSubscription()
	effectiveTrack, trackErr := h.resolveEffectiveTrackMode(origMsg.GetTrackMode(), ov, subDetected)
	if trackErr != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, trackErr)
	}
	isDerivedStandalone := ov != nil && strings.TrimSpace(ov.GetBaseRuntimeId()) != ""
	useLaunchAlias := effectiveTrack == acphostv1.AgentTrackMode_AGENT_TRACK_MODE_OFFICIAL_SUBSCRIPTION || isDerivedStandalone

	bin := h.resolveBinary(origMsg.GetExtraBinDirs(), ov, useLaunchAlias)
	binPath, aliasPrefixArgs, ok, activeAlias := bin.path, bin.prefixArgs, bin.installed, bin.activeAlias
	if !ok || binPath == "" {
		if useLaunchAlias && activeAlias != "" {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("configured launch alias %q for %s was not found on PATH", activeAlias, h.spec.DisplayName))
		}
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("acp runtime %q (%s) is not installed on this machine", h.spec.DisplayName, h.spec.RuntimeID))
	}
	// L42: a program older than the tested minimum is refused (an alias with prefix arguments wraps another program
	// whose version cannot be asked this way).
	if len(aliasPrefixArgs) == 0 {
		if err := h.checkMinVersion(ctx, binPath); err != nil {
			return nil, connect.NewError(connect.CodeFailedPrecondition, err)
		}
	}
	if !useLaunchAlias {
		activeAlias = ""
	}

	msg := origMsg.CloneVT()
	msg.TrackMode = effectiveTrack
	switch effectiveTrack {
	case acphostv1.AgentTrackMode_AGENT_TRACK_MODE_OFFICIAL_SUBSCRIPTION:
		msg.StripNativeTools = false
		msg.GatewayBaseUrl = ""
		msg.GatewayApiType = ""
		msg.DirectBaseUrl = ""
		msg.DirectApiKey = ""
		msg.DirectHeaders = nil
	case acphostv1.AgentTrackMode_AGENT_TRACK_MODE_DIRECT_ENDPOINT:
		msg.StripNativeTools = false
		msg.GatewayBaseUrl = ""
		msg.GatewayApiType = ""
	}

	rtDataDir := strings.TrimSpace(msg.GetRuntimeDataDir())
	if rtDataDir == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("runtime_data_dir is required for acp adapter %q", h.spec.RuntimeID))
	}
	if err := os.MkdirAll(rtDataDir, 0o700); err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("create runtime_data_dir for %q: %w", h.spec.RuntimeID, err))
	}

	baseArgs := slices.Clone(h.spec.DefaultArgs)
	if ov != nil && len(ov.GetDefaultArgs()) > 0 {
		baseArgs = slices.Clone(ov.GetDefaultArgs())
	} else if runtime.GOOS == "linux" && len(h.spec.LinuxExtraArgs) > 0 {
		baseArgs = append(baseArgs, h.spec.LinuxExtraArgs...)
	}
	args := make([]string, 0, len(aliasPrefixArgs)+len(baseArgs))
	args = append(args, aliasPrefixArgs...)
	args = append(args, baseArgs...)

	env := make([]string, 0, len(DefaultSilentEnv)+len(h.spec.ExtraEnv)+12)
	env = append(env, DefaultSilentEnv...)
	env = append(env, h.spec.ExtraEnv...)
	if proxyURL := strings.TrimSpace(msg.GetOutboundProxyUrl()); proxyURL != "" && !strings.EqualFold(proxyURL, "direct") {
		env = append(env,
			"VTL_OUTBOUND_PROXY_URL="+proxyURL,
			"HTTP_PROXY="+proxyURL,
			"HTTPS_PROXY="+proxyURL,
			"ALL_PROXY="+proxyURL,
			"http_proxy="+proxyURL,
			"https_proxy="+proxyURL,
			"all_proxy="+proxyURL,
			"NO_PROXY=127.0.0.1,localhost,::1",
			"no_proxy=127.0.0.1,localhost,::1",
		)
	}

	var cleanupPaths []string
	if len(h.spec.SandboxEphemeralStateEnv) > 0 {
		ephDir, err := os.MkdirTemp(rtDataDir, "ephemeral-state-")
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("create sandbox ephemeral state dir: %w", err))
		}
		_ = os.Chmod(ephDir, 0o700)
		cleanupPaths = append(cleanupPaths, ephDir)
		for _, envKey := range h.spec.SandboxEphemeralStateEnv {
			if strings.TrimSpace(envKey) != "" {
				env = append(env, strings.TrimSpace(envKey)+"="+ephDir)
			}
		}
	}

	defaultRelay := h.spec.CustomRelayStrategy
	if effectiveTrack == acphostv1.AgentTrackMode_AGENT_TRACK_MODE_OFFICIAL_SUBSCRIPTION {
		defaultRelay = h.spec.OfficialRelayStrategy
		if defaultRelay == acphostv1.HistoryRelayStrategy_HISTORY_RELAY_STRATEGY_UNSPECIFIED {
			defaultRelay = acphostv1.HistoryRelayStrategy_HISTORY_RELAY_STRATEGY_SAFE_PROMPT_HANDOFF
		}
	} else if defaultRelay == acphostv1.HistoryRelayStrategy_HISTORY_RELAY_STRATEGY_UNSPECIFIED {
		defaultRelay = acphostv1.HistoryRelayStrategy_HISTORY_RELAY_STRATEGY_SAFE_PROMPT_HANDOFF
	}

	draft := &LaunchDraft{
		ExecutablePath:        binPath,
		ResolvedUnderlyingBin: binPath,
		ActiveLaunchAlias:     activeAlias,
		AliasPrefixArgs:       slices.Clone(aliasPrefixArgs),
		EffectiveTrackMode:    effectiveTrack,
		RelayStrategy:         defaultRelay,
		Args:                  args,
		Env:                   env,
		SessionNewMeta:        make(map[string]any),
		ForceHTTPMCP:          !h.spec.SupportsMcpOverACP,
		EphemeralCleanupPaths: cleanupPaths,
	}

	if h.spec.CustomizeLaunch != nil {
		if err := h.spec.CustomizeLaunch(ctx, msg, draft); err != nil {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
	}

	if effectiveTrack == acphostv1.AgentTrackMode_AGENT_TRACK_MODE_OFFICIAL_SUBSCRIPTION {
		draft.UseProvidersSetRPC = false
		draft.ProvidersSetBaseURL = ""
		draft.ProvidersSetAPIType = ""
		delete(draft.SessionNewMeta, "disableBuiltInTools")
	}

	if ov != nil {
		if len(ov.GetExtraArgs()) > 0 {
			draft.Args = append(draft.Args, ov.GetExtraArgs()...)
		}
		for k, v := range ov.GetExtraEnv() {
			kTrim := strings.TrimSpace(k)
			if kTrim == "" {
				continue
			}
			if effectiveTrack == acphostv1.AgentTrackMode_AGENT_TRACK_MODE_OFFICIAL_SUBSCRIPTION &&
				strings.HasSuffix(strings.ToUpper(kTrim), "_BASE_URL") {
				continue
			}
			draft.Env = append(draft.Env, kTrim+"="+v)
		}
	}

	metaJSON := "{}"
	if len(draft.SessionNewMeta) > 0 {
		if b, err := json.Marshal(draft.SessionNewMeta); err == nil {
			metaJSON = string(b)
		}
	}

	return connect.NewResponse(&acphostv1.PrepareLaunchResponse{
		Plan: &acphostv1.AcpLaunchPlan{
			ExecutablePath:          draft.ExecutablePath,
			Args:                    draft.Args,
			Env:                     draft.Env,
			SessionNewMetaJson:      metaJSON,
			UseProvidersSetRpc:      draft.UseProvidersSetRPC,
			ProvidersSetApiType:     draft.ProvidersSetAPIType,
			ProvidersSetBaseUrl:     draft.ProvidersSetBaseURL,
			ForceHttpMcp:            draft.ForceHTTPMCP,
			OmitMcpInSessionNew:     draft.OmitMcpInSessionNew,
			OmitAdditionalDirs:      draft.OmitAdditionalDirs,
			ResumeAcpSessionId:      draft.ResumeAcpSessionID,
			EphemeralCleanupPaths:   draft.EphemeralCleanupPaths,
			RelayStrategy:           draft.RelayStrategy,
			EffectiveTrackMode:      effectiveTrack,
			CrossAgentToolsOnly:     draft.CrossAgentToolsOnly,
			ReloadToolsInPlace:      draft.ReloadToolsInPlace,
			MountOmitTools:          draft.MountOmitTools,
			MountExtraTools:         draft.MountExtraTools,
			ErrorReplyMarker:        draft.ErrorReplyMarker,
			SubagentModelAliases:    draft.SubagentModelAliases,
			SubagentDefaultModel:    draft.SubagentDefaultModel,
			ConversationModelsBaked: draft.ConversationModelsBaked,
			SubagentModelChoice:     draft.SubagentModelChoice,
			RestartOnModelChange:    draft.RestartOnModelChange,
			AgentNativeAutoMode:     draft.NativeAutoMode,
			NativeDirs:              draft.NativeDirs,
			DispatchesHostSubagents: draft.DispatchesHostSubagents,
		},
	}), nil
}

func (h *Handler) ListExternalSessions(
	ctx context.Context,
	req *connect.Request[acphostv1.AcpAdapterServiceListExternalSessionsRequest],
) (*connect.Response[acphostv1.AcpAdapterServiceListExternalSessionsResponse], error) {
	if h.spec.ListExternalSessions == nil {
		return connect.NewResponse(&acphostv1.AcpAdapterServiceListExternalSessionsResponse{}), nil
	}
	res, err := h.spec.ListExternalSessions(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if res == nil {
		res = &acphostv1.AcpAdapterServiceListExternalSessionsResponse{}
	}
	return connect.NewResponse(res), nil
}

func (h *Handler) ImportExternalSession(
	ctx context.Context,
	req *connect.Request[acphostv1.AcpAdapterServiceImportExternalSessionRequest],
) (*connect.Response[acphostv1.AcpAdapterServiceImportExternalSessionResponse], error) {
	if h.spec.ImportExternalSession == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, fmt.Errorf("adapter %q does not support external session import", h.spec.RuntimeID))
	}
	if req.Msg.LastNRounds != nil && req.Msg.GetLastNRounds() <= 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("last_n_rounds must be a positive integer"))
	}
	res, err := h.spec.ImportExternalSession(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	if res == nil {
		res = &acphostv1.AcpAdapterServiceImportExternalSessionResponse{}
	}
	rounds := slices.DeleteFunc(slices.Clone(res.GetRounds()), func(r *acphostv1.CanonicalRound) bool {
		return r == nil || len(r.GetItems()) == 0
	})
	total := res.GetTotalRounds()
	if uint32(len(rounds)) > total {
		total = uint32(len(rounds))
	}
	if req.Msg.LastNRounds != nil {
		n := int(req.Msg.GetLastNRounds())
		if n < len(rounds) {
			rounds = rounds[len(rounds)-n:]
		}
	}
	res.Rounds = rounds
	res.TotalRounds = total
	return connect.NewResponse(res), nil
}

func (h *Handler) ExportExternalSession(
	ctx context.Context,
	req *connect.Request[acphostv1.AcpAdapterServiceExportExternalSessionRequest],
) (*connect.Response[acphostv1.AcpAdapterServiceExportExternalSessionResponse], error) {
	if h.spec.ExportExternalSession == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, fmt.Errorf("adapter %q does not support external session export", h.spec.RuntimeID))
	}
	res, err := h.spec.ExportExternalSession(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(res), nil
}

func (h *Handler) ListContextSources(
	ctx context.Context,
	req *connect.Request[acphostv1.AcpAdapterServiceListContextSourcesRequest],
) (*connect.Response[acphostv1.AcpAdapterServiceListContextSourcesResponse], error) {
	if h.spec.ListContextSources == nil && h.spec.ListContextSourcesForWorkspaces == nil {
		return connect.NewResponse(&acphostv1.AcpAdapterServiceListContextSourcesResponse{}), nil
	}
	var sources []*acphostv1.AgentContextSource
	if h.spec.ListContextSources != nil {
		s, err := h.spec.ListContextSources(ctx)
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
		sources = append(sources, s...)
	}
	if h.spec.ListContextSourcesForWorkspaces != nil && len(req.Msg.GetWorkspaceRoots()) > 0 {
		ws, err := h.spec.ListContextSourcesForWorkspaces(ctx, req.Msg.GetWorkspaceRoots())
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
		sources = append(sources, ws...)
	}
	return connect.NewResponse(&acphostv1.AcpAdapterServiceListContextSourcesResponse{Supported: true, Sources: sources}), nil
}

func (h *Handler) QueryOfficialQuota(ctx context.Context, req *connect.Request[acphostv1.AcpAdapterServiceQueryOfficialQuotaRequest]) (*connect.Response[acphostv1.AcpAdapterServiceQueryOfficialQuotaResponse], error) {
	if h.spec.QueryOfficialQuota == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("this adapter does not read quota itself"))
	}
	if req.Msg.GetPlan() == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("plan is required"))
	}
	res, err := h.spec.QueryOfficialQuota(ctx, req.Msg.GetRuntimeId(), req.Msg.GetPlan())
	if err != nil {
		return nil, connect.NewError(connect.CodeUnavailable, err)
	}
	return connect.NewResponse(res), nil
}

func (h *Handler) ResolveDownload(ctx context.Context, req *connect.Request[acphostv1.AcpAdapterServiceResolveDownloadRequest]) (*connect.Response[acphostv1.AcpAdapterServiceResolveDownloadResponse], error) {
	if h.spec.ResolveDownload == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("this agent has no official package to download"))
	}
	q, err := resolveQuery(h.spec.InstallSources, DownloadQuery{
		Goos:         req.Msg.GetGoos(),
		Goarch:       req.Msg.GetGoarch(),
		Source:       req.Msg.GetSource(),
		Channel:      req.Msg.GetChannel(),
		Version:      req.Msg.GetVersion(),
		MirrorPrefix: req.Msg.GetMirrorPrefix(),
	})
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	res, err := h.spec.ResolveDownload(ctx, q, llmwire.UpstreamHTTPClientForProxy(req.Msg.GetProxyUrl()))
	if err != nil {
		return nil, connect.NewError(connect.CodeUnavailable, err)
	}
	if res.GetDownloadUrl() != "" && strings.TrimSpace(res.GetExpectedSha256()) == "" {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("%s 的下载包没有官方校验值，不下载", h.spec.DisplayName))
	}
	res.Source = q.Source
	res.Channel = q.Channel
	return connect.NewResponse(res), nil
}

// ProbeBinaryVersion (L42) asks a program for its version the way this adapter does (cached per path, size, mtime).
func (h *Handler) ProbeBinaryVersion(ctx context.Context, req *connect.Request[acphostv1.AcpAdapterServiceProbeBinaryVersionRequest]) (*connect.Response[acphostv1.AcpAdapterServiceProbeBinaryVersionResponse], error) {
	path := strings.TrimSpace(req.Msg.GetExecutablePath())
	if path == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("executable_path is required"))
	}
	v, err := h.probeVersion(ctx, path)
	if err != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	}
	res := &acphostv1.AcpAdapterServiceProbeBinaryVersionResponse{Version: v}
	if h.versioned(path) {
		res.MinVersion = h.spec.MinVersion
	}
	return connect.NewResponse(res), nil
}
