import { type AgentConversationFlowEvent } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
/**
 * Coalesces consecutive file-read (`kind === "read"`, non-explore) events into a single
 * `read` entry by appending subsequent read files onto the leading `read` entry.
 */
export declare function mergeConsecutiveReadEvents(events: readonly AgentConversationFlowEvent[]): AgentConversationFlowEvent[];
export declare function isFlowAnchorEvent(event: AgentConversationFlowEvent): boolean;
export type FlowFoldOf = (event: AgentConversationFlowEvent) => "tool" | "anchor" | undefined;
export declare function buildDisplayEvents(rawEvents: AgentConversationFlowEvent[], _options?: {
    groupChanges?: boolean;
    foldOf?: FlowFoldOf;
}): AgentConversationFlowEvent[];
