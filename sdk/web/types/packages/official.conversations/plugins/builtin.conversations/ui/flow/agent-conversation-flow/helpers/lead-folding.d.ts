import type { AgentConversationFlowEvent } from "../types";
/** 还在等用户批准的调用（事件 id）。已经跑完的不算：审批没人答就停了的，那一行自己写着结果。 */
export declare function callsAwaitingApproval(events: readonly AgentConversationFlowEvent[]): ReadonlySet<string>;
/** 入口：先把审批并到调用上，再把思考并到调用上。 */
export declare function foldLeads(events: readonly AgentConversationFlowEvent[]): AgentConversationFlowEvent[];
/** 前缀里「思考」那段的总时长（毫秒，0 = 不知道）。 */
export declare function leadThoughtDuration(thoughts: readonly AgentConversationFlowEvent[]): number;
