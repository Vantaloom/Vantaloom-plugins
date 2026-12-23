import * as React from "react";
import type { AgentConversationFlowFile } from "../../builtin.conversations/ui/modules/conversation-flow/api";
export declare function CopyButton({ text, label, className }: {
    text: string;
    label?: string;
    className?: string;
}): import("react/jsx-runtime").JSX.Element;
/** 详情里的一段：小标签、内容，右上角可以带复制按钮；aside 是标签行右边的小字（退出码、用时…）。 */
export declare function TraceDetailSection({ label, copy, aside, children, }: {
    label: string;
    copy?: string;
    aside?: React.ReactNode;
    children: React.ReactNode;
}): import("react/jsx-runtime").JSX.Element;
/** 等宽的一块（输出、参数、原文）：保留换行，长行折到下一行。 */
export declare function TraceCodeBlock({ children, className }: {
    children: React.ReactNode;
    className?: string;
}): import("react/jsx-runtime").JSX.Element;
export declare function TraceEmpty({ children }: {
    children: React.ReactNode;
}): import("react/jsx-runtime").JSX.Element;
/**
 * 文件列表：点一行在对话的标签页里打开（文件 → 「文件」标签，open="diff" → 「改动」标签）。
 * 动作经对话的 Cordis 事件发出去，没人接就什么都不发生。
 */
export declare function TraceFileList({ files, conversationId, open, }: {
    files: readonly AgentConversationFlowFile[];
    conversationId: string;
    open?: "file" | "diff";
}): import("react/jsx-runtime").JSX.Element;
/** 一段 diff 文本：+ / − 行着色。 */
export declare function TraceDiffBlock({ diff }: {
    diff: string;
}): import("react/jsx-runtime").JSX.Element;
/**
 * 一串「名字 · 值」（调查模式的时间线、调用参数、环境）：值是等宽字，可整段选中复制；没有值的那一行不显示。
 * hint 是值后面的灰字（「+1.2s 参数流入」这类）。
 */
export declare function TraceKeyValues({ rows, }: {
    rows: readonly {
        label: string;
        value?: React.ReactNode;
        hint?: React.ReactNode;
    }[];
}): import("react/jsx-runtime").JSX.Element;
