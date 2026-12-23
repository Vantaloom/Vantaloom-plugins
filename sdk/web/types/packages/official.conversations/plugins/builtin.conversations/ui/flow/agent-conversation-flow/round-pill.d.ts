/** 事件 id 所属的 runId；不是 run 产的事件返回 ""。 */
export declare function runIdOfEventId(eventId: string): string;
/**
 * 一个视觉轮的真实用量：轮里出现过的**每个** run 各计一次再相加（一轮可以跨好几个
 * run——来信唤醒的续跑、压缩续跑、插话之后的那一段）。一个都查不到返回 undefined
 * （⇒ 只显示时间）。
 */
export declare function roundTokenTotal(eventIds: Iterable<string>, table: ReadonlyMap<string, number>): number | undefined;
/** 紧凑 token 文案（1.2k / 34k / 1.5M）；<=0 返回 ""。轮折叠条与子代理卡共用这一份。 */
export declare function formatTokenCount(n?: number): string;
/**
 * 组装折叠条标题。
 * - 有真实用量（realTokens > 0）：`工作了 {duration} · {N} token`（真实值，**不带 ≈**）。
 * - 无真实用量：`工作了 {duration}`（不显示 token，绝不编）。
 * - duration 为空（mock/无时间戳且算不出）：退化成 `工作了`（+ 可能的 token 段）。
 */
export declare function roundPillTitle(duration: string, realTokens: number | undefined): string;
