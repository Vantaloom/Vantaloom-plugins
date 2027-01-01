import { isRoundCutUserEvent } from "../../../modules/conversation-data/round-cut";
import { isBackgroundWakeNote } from "../note-folding";
import { formatTokenCount } from "../round-pill";
import { type AgentConversationFlowEvent } from "../types";
import { type FlowFoldOf } from "./tool-grouping";
export { isBackgroundWakeNote };
export declare function formatSubagentRuntime(ms?: number): string;
export declare const formatSubagentTokens: typeof formatTokenCount;
export declare function formatRoundDuration(ms?: number): string;
export declare function estimateRoundDurationMs(run: AgentConversationFlowEvent[], bounds?: (number | undefined)[]): number;
export declare function makeRoundGroupEvent(run: AgentConversationFlowEvent[], userEvent: AgentConversationFlowEvent, chunk?: number, realTokens?: number, bounds?: (number | undefined)[]): AgentConversationFlowEvent;
export declare const ROUND_GROUP_MIN = 1;
export { isRoundCutUserEvent };
export declare function isRoundCutEvent(event: AgentConversationFlowEvent): boolean;
export declare function buildRoundGroups(events: AgentConversationFlowEvent[], finalReplyIds: ReadonlySet<string>, roundTokens?: ReadonlyMap<string, number>, options?: {
    running?: boolean;
    liveActivity?: string;
    foldOf?: FlowFoldOf;
    /** 懒加载进来的一轮子事件要过的显示管线（过滤、并审批 / 思考、计划、错误标注）——和主列表同一条。 */
    prepareLoaded?: (events: readonly AgentConversationFlowEvent[]) => AgentConversationFlowEvent[];
}): AgentConversationFlowEvent[];
