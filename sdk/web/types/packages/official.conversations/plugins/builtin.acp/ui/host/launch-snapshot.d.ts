import type { AcpRuntimeOverride, AcpTrackMode, AgentRuntime, ConversationLaunchSnapshot } from "../modules/acp/api";
/** 会话用的是哪个智能体。最早的会话没记这一项，那时只有 Vantaloom Agent。 */
export declare function conversationRuntimeId(record: {
    runtime?: string;
} | undefined): string;
export declare function parseConversationLaunchSnapshot(raw: string | undefined): ConversationLaunchSnapshot | null;
export declare function serializeConversationLaunchSnapshot(snap: ConversationLaunchSnapshot): string;
export declare function computeConnectionPoolKey(runtimeId: string, trackMode: AcpTrackMode): string;
export declare function resolveRuntimeDefaultTrackMode(runtimeId: string, runtime?: AgentRuntime, override?: AcpRuntimeOverride, baseRuntime?: AgentRuntime): AcpTrackMode;
