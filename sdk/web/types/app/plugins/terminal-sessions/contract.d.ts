/** 改终端的所属会话：先 clear（清空 = 转成用户终端），再拿掉 remove，再加上 add。 */
export interface TerminalConversationChange {
    add?: readonly string[];
    remove?: readonly string[];
    clear?: boolean;
}
/** 显示用的名字。 */
export declare function terminalName(session: {
    name?: string;
    autoName: string;
}): string;
export declare function isLive(status: string): boolean;
/** 智能体终端 = 属于至少一个会话（L62）。 */
export declare function isAgentTerminal(session: {
    conversationIds: readonly string[];
}): boolean;
/** 这个终端属于这个会话。 */
export declare function terminalBelongsTo(session: {
    conversationIds: readonly string[];
}, conversationId: string): boolean;
/** 归属改完之后的样子（与终端核心同一规则：先清空、再拿掉、再加上，不重复、保持顺序）。 */
export declare function applyConversationChange(current: readonly string[], change: TerminalConversationChange): readonly string[];
