import type { Context } from "cordis";
import type { ConversationRecord, ForkConversationOptions } from "../modules/conversation-data/api";
export interface ForkRequest {
    /** 只带到这一轮（含）为止；不给就是整段会话。 */
    upToRoundId?: string;
    /** 新标题；不给由后端在原标题前加「Fork · 」。 */
    title?: string;
    /** 换智能体 / 连接模式（Fork 对话框）。不给就是原样复制：同一个智能体、可用模型、启动快照，什么都不改。 */
    target?: Omit<ForkConversationOptions, "asyncExecution">;
}
/** fork 一个会话并立刻打开新会话（复制在后台进行，会话页显示进度）。失败时提示并返回 null。 */
export declare function forkAndOpen(ctx: Context, sourceId: string, request?: ForkRequest): Promise<ConversationRecord | null>;
