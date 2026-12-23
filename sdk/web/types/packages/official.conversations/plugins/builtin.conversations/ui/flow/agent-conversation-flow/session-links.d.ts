export interface SessionLink {
    /** 链接原文（悬停提示、「复制链接」都用它）。 */
    href: string;
    conversationId: string;
    /** 跨机会话链接（`vantaloom://machines/<机器id>/sessions/...`）：目标机器的 nodeId。 */
    machineId?: string;
    /** 带轮次的链接：那一轮的 id。 */
    roundId?: string;
}
/** 链接目标是不是会话链接（精确形状），是就拆出机器 id（可选）、会话 id 与轮 id。 */
export declare function parseSessionLink(target: string): SessionLink | null;
/**
 * token 上显示的字：宿主给的（会话当前标题，带轮次的已接上「第 N 轮」）；会话不在前端的会话记录里时没有当前标题，
 * 用作者写的链接文字，那也是空的就用会话 id。渲染与行高都用它，宽度才对得上。
 */
export declare function sessionLinkText(resolved: string | null | undefined, authored: string, link: SessionLink): string;
