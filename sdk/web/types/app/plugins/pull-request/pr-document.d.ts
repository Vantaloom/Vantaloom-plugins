import * as React from "react";
import { type PrBug, type PullRequest } from "@vantaloom/plugin-sdk/plugins/pull-requests/api";
export declare function BranchChip({ name }: {
    name: string;
}): React.JSX.Element;
/** 标题块：大标题 → 状态 · 作者 · 时间 · 文件数 · 增删 → 两个分支。 */
export declare function PrOverview({ pr, className }: {
    pr: PullRequest;
    className?: string;
}): React.JSX.Element;
export declare function CheckIcon({ state }: {
    state: PullRequest["checks"][number]["state"];
}): React.JSX.Element;
export declare function formatSeconds(seconds: number): string;
export declare function checksSummary(pr: PullRequest): {
    text: string;
    tone: "ok" | "fail" | "running" | "none";
};
export interface PrDocumentHandle {
    /** 到「说明」里这个问题所在的文件卡（展开它、滚过去）。 */
    jumpToBug: (bug: PrBug) => void;
}
export declare const PrDocument: React.ForwardRefExoticComponent<{
    pr: PullRequest;
    /** 会话（打开文件、引用都在这一组里）。 */
    groupId: string;
    variant: "tab" | "page";
    /** 往这个会话的输入框里加一段（「引用文件」）。 */
    quote: (text: string) => void;
    /** 改动到此为止下面的「就这个 PR 聊聊」（审查页切到对话）。 */
    onChat?: () => void;
} & React.RefAttributes<PrDocumentHandle>>;
