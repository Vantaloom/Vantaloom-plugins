import type { AgentConversationFlowEvent } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
type PlanStep = NonNullable<AgentConversationFlowEvent["planSteps"]>[number];
export declare function foldPlans(events: readonly AgentConversationFlowEvent[]): AgentConversationFlowEvent[];
/** 一组事件里最后一份计划的步骤（组头的「步骤 x/y」用）。 */
export declare function latestPlanSteps(events: readonly AgentConversationFlowEvent[] | undefined): readonly PlanStep[];
export {};
