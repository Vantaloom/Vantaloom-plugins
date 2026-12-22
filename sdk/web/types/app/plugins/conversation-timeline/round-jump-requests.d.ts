/** 目标会话的时间轴最多等这么久（导航 + 会话载入）。 */
export declare const ROUND_JUMP_WAIT_MS = 10000;
/** 请时间轴把 conversationId 滚到 roundId 那一轮（取代之前还没落下的请求）。 */
export declare function requestRoundJump(conversationId: string, roundId: string, now?: number): void;
/** 时间轴取走给自己会话的请求（取了就没了）；不是给它的、或者过期了给 null（过期的顺手扔掉）。 */
export declare function takeRoundJump(conversationId: string, now?: number): string | null;
export declare function subscribeRoundJumps(listener: () => void): () => void;
