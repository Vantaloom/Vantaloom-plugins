import * as React from "react";
import { type AgentConversationFlowEvent, type AgentConversationFlowFile, type AgentConversationFlowLabels, type AgentDeliverableContext } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
export declare const LazyRoundLoaderContext: React.Context<((roundId: string) => void) | undefined>;
declare function RoundGroupLine({ event, labels, deliverable, onOpenFile, onBranchAssistantMessage, onRetry, onContinue, }: {
    event: AgentConversationFlowEvent;
    labels?: AgentConversationFlowLabels;
    deliverable?: AgentDeliverableContext;
    onOpenFile?: (file: AgentConversationFlowFile) => void;
    onBranchAssistantMessage?: (event: AgentConversationFlowEvent) => void;
    onRetry?: (event: AgentConversationFlowEvent) => void;
    onContinue?: () => void;
}): React.JSX.Element;
declare function RoundStatusLine({ event }: {
    event: AgentConversationFlowEvent;
}): React.JSX.Element;
declare function ExpandableEventLine({ event, autoOpen, trailing, children, }: {
    event: AgentConversationFlowEvent;
    autoOpen: boolean;
    /** 行尾自己能点的东西（见 FlowLineButton.trailing）。 */
    trailing?: React.ReactNode;
    children: React.ReactNode;
}): React.JSX.Element;
export { RoundGroupLine, RoundStatusLine, ExpandableEventLine };
