import * as React from "react";
import type { FlowRollbackAction } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
import type { AgentConversationFlowEvent, AgentConversationFlowFile, AgentConversationFlowLabels, AgentDeliverableContext } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
/** 画一行拿到的东西（每条 FlowRowEntry 的 render 收到的就是它）。 */
export interface ConversationEventProps {
    event: AgentConversationFlowEvent;
    autoOpen: boolean;
    showActions?: boolean;
    labels?: AgentConversationFlowLabels;
    deliverable?: AgentDeliverableContext;
    onOpenFile?: (file: AgentConversationFlowFile) => void;
    rollbackActions?: readonly FlowRollbackAction[];
    onBranchAssistantMessage?: (event: AgentConversationFlowEvent) => void;
    onRetry?: (event: AgentConversationFlowEvent) => void;
    onContinue?: () => void;
}
/**
 * 缝 conversation.row 的默认实现：按登记表挑行；一条都没挑中就画通用的一行。
 * 带前缀的行（并进来的思考、审批结果，见 rows/row-lead.tsx）外面套一层供前缀数据；不带的套一层空的，
 * 免得组里的子行拿到外层行的前缀。
 */
declare const FlowRowDispatcher: React.NamedExoticComponent<ConversationEventProps>;
declare const ConversationEvent: React.NamedExoticComponent<ConversationEventProps>;
export { ConversationEvent, FlowRowDispatcher };
