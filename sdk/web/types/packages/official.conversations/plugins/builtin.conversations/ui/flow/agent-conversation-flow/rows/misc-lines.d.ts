import { ThoughtScrollBox } from "./thought-scroll-box";
import { type AgentConversationFlowEvent, type AgentConversationFlowLabels } from "../types";
declare function ActionEventLine({ event }: {
    event: AgentConversationFlowEvent;
}): import("react/jsx-runtime").JSX.Element;
declare const EXPANDED_TOOL_DETAIL_CLASS = "mt-1 space-y-1.5 text-sm text-muted-foreground";
declare function SystemNoteLine({ event }: {
    event: AgentConversationFlowEvent;
}): import("react/jsx-runtime").JSX.Element;
declare function ErrorEventLine({ event, onRetry, }: {
    event: AgentConversationFlowEvent;
    onRetry?: (event: AgentConversationFlowEvent) => void;
}): import("react/jsx-runtime").JSX.Element;
declare function ThoughtEventLine({ event, labels, }: {
    event: AgentConversationFlowEvent;
    labels?: AgentConversationFlowLabels;
}): import("react/jsx-runtime").JSX.Element;
export { ActionEventLine, SystemNoteLine, ErrorEventLine, ThoughtEventLine, ThoughtScrollBox, EXPANDED_TOOL_DETAIL_CLASS, };
