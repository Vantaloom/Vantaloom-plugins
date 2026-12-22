import type { AcpRuntimeOverride, AcpTrackMode, AgentRuntime, ConversationLaunchSnapshot } from "./api";
export declare function parseConversationLaunchSnapshot(raw: string | undefined): ConversationLaunchSnapshot | null;
export declare function serializeConversationLaunchSnapshot(snap: ConversationLaunchSnapshot): string;
export declare function computeConnectionPoolKey(runtimeId: string, trackMode: AcpTrackMode): string;
export declare function resolveRuntimeDefaultTrackMode(runtimeId: string, runtime?: AgentRuntime, override?: AcpRuntimeOverride, baseRuntime?: AgentRuntime): AcpTrackMode;
