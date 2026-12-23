import type { AgentConversationFlowEvent } from "../types/event-types";
export interface ApprovalLine {
    text: string;
    /** 没让它跑：标红。 */
    rejected: boolean;
}
/** 轨迹里这一行下面有没有「审批」：有经过就有；跑完了的命令没有经过，也写明没有。 */
export declare function hasApprovalLine(event: AgentConversationFlowEvent, running: boolean): boolean;
/** 展开的命令卡片里要不要写：在等批准的、有经过的写；只读命令直接放行、旧会话没有记录的，没什么可说。 */
export declare function hasApprovalDetail(event: AgentConversationFlowEvent): boolean;
export declare function approvalLine(event: AgentConversationFlowEvent, awaiting?: boolean): ApprovalLine;
