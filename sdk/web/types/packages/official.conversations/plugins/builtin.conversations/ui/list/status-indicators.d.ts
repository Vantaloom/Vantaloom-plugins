import { type SidebarConversation } from "../modules/conversation-list/contract";
export declare function StatusDot({ active }: {
    active: boolean;
}): import("react/jsx-runtime").JSX.Element;
export declare function RowStateDot({ conversation, active, }: {
    conversation: SidebarConversation;
    active: boolean;
}): import("react/jsx-runtime").JSX.Element;
type ConversationAgentRef = Pick<SidebarConversation, "runtime" | "runtimeName" | "machine">;
/**
 * 会话所属智能体的图标本身（不带提示、不带外框，大小由 className 定）：侧栏会话行与回复里的会话链接（L55）共用，
 * 两处是同一个图标。
 */
export declare function ConversationAgentGlyph({ conversation, className }: {
    conversation: ConversationAgentRef;
    className?: string;
}): import("react/jsx-runtime").JSX.Element;
/** 会话所属智能体图标（Vantaloom / Claude Code / Codex / Antigravity / 派生智能体）。 */
export declare function RowAgentIcon({ conversation }: {
    conversation: SidebarConversation;
}): import("react/jsx-runtime").JSX.Element;
/** 自定义智能体 / 自动化开的会话：标题前一个带颜色的小图标（悬停看名字）。 */
export declare function RowBadges({ conversation }: {
    conversation: SidebarConversation;
}): import("react/jsx-runtime").JSX.Element;
/** 行尾的机器小标：图标 + 机器名的第一段（悬停看全名）。名字从多机互联服务取。 */
export declare function RowMachine({ id, className }: {
    id: string;
    className?: string;
}): import("react/jsx-runtime").JSX.Element;
export {};
