import { type AgentConversationFlowEvent } from "../../builtin.conversations/ui/modules/conversation-flow/api";
import { type TraceKindEntry } from "./modules/companion-trace/extension-points";
export type TraceStatus = "running" | "failed" | "done";
export interface TraceRow {
    id: string;
    event: AgentConversationFlowEvent;
    entry: TraceKindEntry;
    status: TraceStatus;
    text: string;
    /** 下面还有一行「审批」（对话流的 approval-line.ts）。 */
    approval: boolean;
    /** 在等用户批准，还没开始跑。 */
    awaitingApproval: boolean;
}
export interface TraceGroup {
    id: string;
    /** 这一轮的开头：用户消息，或叫醒它的来信。对话最前面没有开头的那几条没有。 */
    head?: TraceRow;
    rows: TraceRow[];
}
export declare function traceStatus(event: AgentConversationFlowEvent): TraceStatus;
/** 事件 → 按轮分组。挑不到条目、条目说不进轨迹、或者没有字可显示的事件不出行（轮的开头除外）。 */
export declare function buildTraceGroups(events: readonly AgentConversationFlowEvent[], entries: readonly TraceKindEntry[]): TraceGroup[];
export interface TraceFilter {
    text: string[];
    notText: string[];
    types: Set<string>;
    notTypes: Set<string>;
    statuses: Set<TraceStatus>;
    notStatuses: Set<TraceStatus>;
}
export declare function parseTraceFilter(query: string): TraceFilter;
export declare function isEmptyFilter(filter: TraceFilter): boolean;
export declare function matchTraceRow(row: TraceRow, filter: TraceFilter): boolean;
/** 筛过的分组：一轮里有调用对得上就留着这一轮（开头作上下文）；只写了字的筛选也认对得上的开头。 */
export declare function filterTraceGroups(groups: readonly TraceGroup[], filter: TraceFilter): TraceGroup[];
/** 行尾的相对时间：刚刚 / 5分钟 / 2小时 / 7天 / 3个月。 */
export declare function relativeTime(ms: number, now: number): string;
/** 详情标题上的时刻：HH:mm:ss（不是今天的带上月日）。 */
export declare function clockTime(ms: number, now: number): string;
export declare function fullTime(ms: number): string;
export { formatDuration } from "../../builtin.conversations/ui/modules/conversation-flow/api";
/** 一段多行文字的第一行（行里显示用），去掉 Markdown 的行首记号。 */
export declare function firstLine(text: string | undefined): string;
export type TraceFilterField = "type" | "status";
/** 某一栏里哪些值是勾着的（没写记号 = 全勾）。 */
export declare function filterSelection(filter: TraceFilter, field: TraceFilterField, all: readonly string[]): Set<string>;
/** 把某一栏的勾选写回搜索框：全勾 = 不写；勾掉的少就写 `-type:x`，勾着的少就写 `type:a|b`。 */
export declare function withFieldSelection(query: string, field: TraceFilterField, selected: ReadonlySet<string>, all: readonly string[]): string;
export interface TraceTask {
    id: string;
    title: string;
    status: string;
    detail?: string;
}
/** 一次计划调用（或发布的计划）→ 任务清单的一行行。 */
export declare function planTasks(event: AgentConversationFlowEvent): TraceTask[];
/** 对话里最新的一份任务清单（task 事件是整份快照；没有就看计划步骤）。 */
export declare function latestTasks(events: readonly AgentConversationFlowEvent[]): TraceTask[] | undefined;
/** 精确到毫秒的时刻：HH:mm:ss.SSS。 */
export declare function preciseTime(ms: number): string;
/** 是 JSON 就排版成缩进两格的样子，不是就原样。 */
export declare function prettyJson(text: string): string;
export declare function byteLength(text: string): number;
export declare function formatBytes(bytes: number): string;
