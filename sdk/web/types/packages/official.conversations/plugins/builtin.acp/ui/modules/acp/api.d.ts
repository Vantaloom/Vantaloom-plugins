import "../../../../../ambient"
import "cordis"
export { createAcpAgentPlugin, registerAcpAgentKindAndSettings, type AcpAgentPluginInit, } from "../../host/agent-plugin-kit";
export { AcpAdapterSettingsPage } from "../../host/adapter-settings-page";
export { AvailableModelsDialog, type AvailableModelsPatch, type AvailableModelsValue, } from "../../host/available-models-dialog";
export { BRAND_ICON_PRESET_KEYS, createLobeAgentBrandIcon, getAcpRuntimeIconComponent, type LobeBrandIconComp, RuntimeBrandIcon, useBrandIconPresetKeys, } from "../../host/brand-icons";
export { computeConnectionPoolKey, conversationRuntimeId, parseConversationLaunchSnapshot, resolveRuntimeDefaultTrackMode, serializeConversationLaunchSnapshot, } from "./contract";
export type { AcpOfficialModel, AcpQuotaWindow, AcpRuntimeOverride, AcpRuntimeQuotaSnapshot, AcpTrackMode, AgentInstallSourceInfo, AgentRuntime, AgentRuntimesService, ConversationLaunchSnapshot, RuntimeDownloadOptions, RuntimeDownloadResolution, RuntimeInstallBlocker, RuntimeInstallCheck, RuntimeInstallOptions, RuntimeInstallResult, } from "../../host/runtime-types";
import type { AcpOfficialModel, AcpRuntimeOverride, AcpTrackMode, AgentRuntime, AgentRuntimesService, ConversationLaunchSnapshot } from "../../host/runtime-types";
export declare const AGENT_RUNTIMES_SERVICE = "agentRuntimes";
declare module "cordis" {
    interface Context {
        agentRuntimes: AgentRuntimesService;
    }
}
export declare function buildConversationLaunchSnapshot(ctx: {
    get?: (name: string) => unknown;
}, runtimeId: string, machine?: string, trackOverride?: AcpTrackMode): ConversationLaunchSnapshot;
export declare function resolveInitialConversationPool(ctx: {
    get?: (name: string) => unknown;
}, runtimeId: string, machine?: string): {
    trackMode: AcpTrackMode;
    connectionPoolKey: string;
};
export declare function getEnabledRuntimePoolModels(runtime: AgentRuntime | undefined, trackMode: "official" | "direct", override?: AcpRuntimeOverride): readonly AcpOfficialModel[];
export declare function getComposerVisibleRuntimePoolModels(runtime: AgentRuntime | undefined, trackMode: "official" | "direct", override?: AcpRuntimeOverride): readonly AcpOfficialModel[];
export declare function useAgentRuntimes(nodeId?: string): AgentRuntimesService | undefined;
export declare function useAgentRuntimeList(machine?: {
    id: string;
    os?: string;
}): readonly AgentRuntime[];
export declare function useAcpRuntimeOverrides(nodeId?: string): readonly AcpRuntimeOverride[];
export declare function useConversationTrackMode(conversationId: string, runtimeId: string, nodeId?: string): AcpTrackMode;
export declare function useRuntimeName(id: string, machine?: {
    id: string;
    os?: string;
}): string;
