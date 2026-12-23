import type { AgentConversationFlowEvent } from "./event-types";
export declare function isToolCallEvent(event: AgentConversationFlowEvent): boolean;
export declare function displayText(event: AgentConversationFlowEvent, field: "title" | "detail"): string | undefined;
export declare function hasTranslation(event: AgentConversationFlowEvent): boolean;
export declare function getFileDisplayName(name: string): string;
export declare function getEventRowKey(event: AgentConversationFlowEvent, index: number): string;
