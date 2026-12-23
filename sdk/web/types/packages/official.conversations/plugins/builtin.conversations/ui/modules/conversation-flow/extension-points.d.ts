import "../../../../../ambient"
import type * as React from "react";
import type { AgentConversationFlowEvent } from "../../flow/agent-conversation-flow/types";
import type { ConversationEventProps } from "../../flow/agent-conversation-flow/rows/dispatcher";
export declare const FLOW_ROWS = "conversation.flow-rows";
/**
 * 不在对话流里单独占行的事件（由别的行代为展示——比如提问工具的调用由提问那一行展示）；轨迹里照常可见。
 * entry: FlowEventFilterEntry
 */
export declare const FLOW_EVENT_FILTERS = "conversation.flow-event-filters";
export interface FlowEventFilterEntry {
    id: string;
    /** 返回 true = 这条不单独占行（纯函数，按事件内容判断）。 */
    hide: (event: AgentConversationFlowEvent) => boolean;
}
/** 写在 kinds 里表示「任何 kind」：在所有按 kind 登记的条目之后才试。 */
export declare const FLOW_ROW_ANY = "*";
export interface FlowRowEntry {
    id: string;
    /** 同一种 kind 有好几条时，小的先试。 */
    order?: number;
    /** 认哪些事件 kind（可以写 FLOW_ROW_ANY）。 */
    kinds: readonly string[];
    /** 同一种 kind 再细分（比如 read 里动作是「探索」的那些）；不写 = 这些 kind 都归它。 */
    match?: (event: AgentConversationFlowEvent) => boolean;
    render: (props: ConversationEventProps) => React.ReactNode;
    /**
     * 折叠：tool = 和读取 / 搜索一样折进工具组与「工作了」组；anchor = 永不折叠、始终露在外面（汇报、视图）。
     * 不写 = 按对话流的内置规则（内置的行都不写）。
     */
    fold?: "tool" | "anchor";
}
/** 按上面的规则给一个事件挑行（对话流画行、算折叠都用它）。 */
export declare function pickFlowRow(entries: ReadonlyArray<FlowRowEntry>, event: AgentConversationFlowEvent): FlowRowEntry | undefined;
export type { ConversationEventProps };
/**
 * 每一轮（一条用户消息到下一条之间）里各块排在哪。按 order 从小到大依次交给每个登记的插件，后一个拿到前一个的结果。
 * entry: FlowRoundLayoutEntry
 *
 * 例：把「工作中」放到最后一句话下面——
 *   arrange: (blocks) => [...blocks.filter((b) => b.part !== "status"), ...blocks.filter((b) => b.part === "status")]
 */
export declare const FLOW_ROUND_LAYOUTS = "conversation.flow-round-layouts";
export interface FlowRoundBlock {
    /**
     * status = 「工作中 12s / 工作了 2m」，紧挨在 process 前面时画在它的标题上，挪开就单独占一行；
     * process = 折起来的工作过程；reply = 智能体说的话；artifacts = 这一轮的产物；event = 其余单独占行的事件（提问、审批、报错……）。
     */
    part: "status" | "process" | "reply" | "artifacts" | "event";
    /** 这一块画的那一行。长什么样由 FLOW_ROWS 里认它 kind 的条目决定（状态行的 kind 是 roundstatus）。 */
    event: AgentConversationFlowEvent;
}
export interface FlowRoundInfo {
    /** 这一轮开头那条用户消息 / 来信的 id。 */
    id: string;
    /** 还在跑。 */
    live: boolean;
}
export interface FlowRoundLayoutEntry {
    id: string;
    order?: number;
    /** 纯函数：返回新的先后；去掉一块就是不显示它，也可以插进自己的块（event.id 不能重复）。抛错时这一条不生效并记进外壳日志。 */
    arrange: (blocks: readonly FlowRoundBlock[], round: FlowRoundInfo) => readonly FlowRoundBlock[];
}
/**
 * 右键对话流里一行时的菜单项（贡献列表）：接在那一行自己的菜单后面（提问、回复、命令结果）。内置的「引用进消息」
 * 也是这么登记的；fork、回退、检查调用、翻译这类由提供它们的插件各自登记。同 group 的挨在一起，组与组之间一道分隔线；
 * 同 id 后登记的取代先登记的。
 */
export declare const FLOW_ROW_ACTIONS = "conversation.flow-row-actions";
export interface FlowRowActionContext {
    /** 标签页组 = 会话的 id（发 CONVERSATION_EVENTS 时用）。 */
    groupId: string;
    /** 被右键的那一行。 */
    event: AgentConversationFlowEvent;
    /** 选中的文字（没选是空串）。 */
    selection: string;
}
export interface FlowRowActionEntry {
    id: string;
    order?: number;
    /** 分组（selection / quote / inspect / history …）。 */
    group: string;
    icon?: React.ComponentType<{
        className?: string;
    }>;
    /** 菜单上的字（渲染时现取，跟着语言走）。 */
    label: (context: FlowRowActionContext) => string;
    /** 这一行要不要这一项；不写 = 总有。 */
    visible?: (context: FlowRowActionContext) => boolean;
    disabled?: (context: FlowRowActionContext) => boolean;
    run: (context: FlowRowActionContext) => void;
}
export declare const FLOW_SLOTS: {
    /** 组头那一行后面的小件（计划的「◯ 步骤 x/y」）。context: RoundHeadContext */
    readonly roundHeadInline: "conversation-flow.round-head.inline";
    /** 组头下面、组内容上面的一块（计划的任务卡）；组收起时也在。context: RoundHeadContext */
    readonly roundHeadBelow: "conversation-flow.round-head.below";
};
export interface RoundHeadContext {
    /** 这一组（kind: "roundgroup"）；组里的事件在 groupedEvents。 */
    event: AgentConversationFlowEvent;
    /** 这一轮还在跑。 */
    live: boolean;
}
