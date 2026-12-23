import type { AgentConversationFlowEvent } from "../types/event-types";
/** 一条命令的审批经过，写全文：轨迹详情和展开的命令卡片共用。没让它跑的标红。 */
export declare function ApprovalText({ event, awaiting, className }: {
    event: AgentConversationFlowEvent;
    awaiting?: boolean;
    className?: string;
}): import("react/jsx-runtime").JSX.Element;
