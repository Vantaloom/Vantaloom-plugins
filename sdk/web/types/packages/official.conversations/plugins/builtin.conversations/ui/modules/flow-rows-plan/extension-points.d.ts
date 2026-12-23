import "../../../../../ambient"
import type { AgentConversationFlowEvent } from "../conversation-flow/api";
export declare const PLAN_VIEWERS = "flow-rows-plan.viewers";
/** plan = 计划文档；spec = 规格文件；tasks = 任务清单。 */
export type PlanViewKind = "plan" | "spec" | "tasks";
export interface PlanViewRequest {
    kind: PlanViewKind;
    /** 被点的那一行。 */
    event: AgentConversationFlowEvent;
    /** spec：规格文件路径（event.specPath）；plan：计划文档路径（event.planDocPath，可能没有）。 */
    path?: string;
    conversationId: string;
    /** 标签页组（发 CONVERSATION_EVENTS 时用）。 */
    groupId: string;
}
export interface PlanViewerEntry {
    /** 同 id 后登记的取代先登记的。 */
    id: string;
    order?: number;
    /** 能打开哪几种。 */
    opens: readonly PlanViewKind[];
    open: (request: PlanViewRequest) => void;
}
