import type { AgentConversationFlowEvent, AgentConversationFlowGoal } from "../../modules/conversation-flow/api";
import { type GoalRingMotion, type GoalRingTone } from "./goal-ring-model";
export type PlanStep = NonNullable<AgentConversationFlowEvent["planSteps"]>[number];
export declare function planProgress(steps: readonly PlanStep[]): {
    done: number;
    total: number;
    complete: boolean;
};
/**
 * 进度圆环：底圈淡、已完成的那一段实线（currentColor）。目标行（L81）用同一个环，只多三样：tone（颜色，不给 = 跟着这一行）、
 * motion（进行中呼吸 / 完成时弹一下）、dashed（待确认的虚线底圈）。
 */
export declare function ProgressRing({ done, total, className, tone, motion, dashed, }: {
    done: number;
    total: number;
    className?: string;
    tone?: GoalRingTone;
    motion?: GoalRingMotion;
    dashed?: boolean;
}): import("react/jsx-runtime").JSX.Element;
/** 「◯ 步骤 x/y」：不倾斜，圆环在前。 */
export declare function PlanStepsBadge({ steps, goal }: {
    steps: readonly PlanStep[];
    goal?: AgentConversationFlowGoal;
}): import("react/jsx-runtime").JSX.Element;
/** 「◯ 进行中」：目标行的圆环与状态词（goal-ring-model.ts），排版与「◯ 步骤 x/y」一样，颜色跟着状态走。 */
export declare function GoalBadge({ goal }: {
    goal: AgentConversationFlowGoal;
}): import("react/jsx-runtime").JSX.Element;
/** 步骤列表：完成的打勾、进行中的实心点、没做的空圈；条目多时在容器里滚（容器给高度上限）。 */
export declare function PlanStepList({ steps, className }: {
    steps: readonly PlanStep[];
    className?: string;
}): import("react/jsx-runtime").JSX.Element;
