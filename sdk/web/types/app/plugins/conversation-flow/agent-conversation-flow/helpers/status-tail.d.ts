import type { AgentConversationFlowEvent } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
export declare function isReadFileEvent(event: AgentConversationFlowEvent): boolean;
export declare function isRunningToolEvent(event: AgentConversationFlowEvent): boolean;
export declare function getToolDetailContent(event: AgentConversationFlowEvent): string;
export declare function isEmptyAssistantPlaceholder(event: AgentConversationFlowEvent): boolean;
export declare function shouldRenderConversationEvent(event: AgentConversationFlowEvent): boolean;
export type StatusTailActivity = "thinking" | "working" | "executing";
export type ConversationStatusTailState = {
    mode: "retry";
    retryAttempt: number;
    retryMax: number;
    errorDetail: string;
    httpStatus?: number;
} | {
    mode: "working";
    label: string;
    activity: StatusTailActivity;
};
export declare const STATUS_TAIL_RESERVE = 40;
export declare function isPluginEventKind(kind: string): boolean;
export declare function deriveStatusTail(events: AgentConversationFlowEvent[], modelActivity?: string | null): ConversationStatusTailState | null;
export declare function statusTailActivity(event: AgentConversationFlowEvent): StatusTailActivity;
export declare function workingTailLabel(event: AgentConversationFlowEvent | undefined, activity: StatusTailActivity): string;
export declare function shouldAutoOpenEvent(event: AgentConversationFlowEvent, index: number, lastNonReadIdx: number): boolean;
export declare function lastNonReadIndex(events: readonly AgentConversationFlowEvent[]): number;
