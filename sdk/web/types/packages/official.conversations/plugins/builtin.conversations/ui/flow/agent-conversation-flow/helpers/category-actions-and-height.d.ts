import type { AgentConversationFlowEvent } from "../types";
export declare function stripPlanGlyph(title: string): string;
export declare function planCategoryAction(event: AgentConversationFlowEvent): {
    category: string;
    action: string;
};
export declare function browserCategoryAction(event: AgentConversationFlowEvent): {
    category: string;
    action: string;
};
export declare function orchestrationHint(event: AgentConversationFlowEvent): string;
export declare function estimateEventHeight(event: AgentConversationFlowEvent): number;
