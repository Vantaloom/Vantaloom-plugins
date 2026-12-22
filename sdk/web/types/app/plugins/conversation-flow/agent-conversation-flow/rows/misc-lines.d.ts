import * as React from "react";
import { ThoughtScrollBox } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/rows/thought-scroll-box";
import { type AgentConversationFlowEvent, type AgentConversationFlowLabels } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
declare function ActionEventLine({ event }: {
    event: AgentConversationFlowEvent;
}): React.JSX.Element;
declare const EXPANDED_TOOL_DETAIL_CLASS = "mt-1 space-y-1.5 text-sm text-muted-foreground";
declare function SystemNoteLine({ event }: {
    event: AgentConversationFlowEvent;
}): React.JSX.Element;
declare function ErrorEventLine({ event, onRetry, }: {
    event: AgentConversationFlowEvent;
    onRetry?: (event: AgentConversationFlowEvent) => void;
}): React.JSX.Element;
declare function ThoughtEventLine({ event, labels, }: {
    event: AgentConversationFlowEvent;
    labels?: AgentConversationFlowLabels;
}): React.JSX.Element;
export { ActionEventLine, SystemNoteLine, ErrorEventLine, ThoughtEventLine, ThoughtScrollBox, EXPANDED_TOOL_DETAIL_CLASS, };
