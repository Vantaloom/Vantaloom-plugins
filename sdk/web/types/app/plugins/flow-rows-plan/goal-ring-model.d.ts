import type { AgentConversationFlowGoal } from "@vantaloom/plugin-sdk/plugins/conversation-flow/api";
export type GoalRingTone = "info" | "warning" | "success" | "muted";
export type GoalRingMotion = "none" | "breathe" | "pop";
export interface GoalRingModel {
    /** 实线弧占整圈的比例（0–1）。 */
    ratio: number;
    tone: GoalRingTone;
    motion: GoalRingMotion;
    dashed: boolean;
    /** 状态词的键（flow-rows-plan 词典 goal.status.*）；不认识的状态原样显示，见 rawStatus。 */
    statusKey: string;
    rawStatus?: string;
}
export declare function goalRingModel(goal: AgentConversationFlowGoal): GoalRingModel;
/** 一组（一轮）里最近的目标快照：组头「步骤 x/y」前的圆环有目标时用目标的颜色与微动效，字改成「任务模式 步骤 x/y」（12-17 用户定）。 */
export declare function latestRoundGoal(events: readonly {
    kind?: string;
    goal?: AgentConversationFlowGoal;
}[] | undefined): AgentConversationFlowGoal | undefined;
