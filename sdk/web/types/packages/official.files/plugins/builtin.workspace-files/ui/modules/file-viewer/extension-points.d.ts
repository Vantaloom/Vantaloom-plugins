import "../../../../../ambient"
import "cordis"
import type * as React from "react";
import type { LabelText } from "@vantaloom/workbench-kernel";
import type { FileContent, WorkspaceRoot } from "../workspace-files/api";
export declare const FILE_PREVIEWERS = "file-viewer.previewers";
export declare const FILE_QUICK_LISTS = "file-viewer.quick-lists";
export declare const FILE_VIEWER_SLOTS: {
    /** 表头右边的按钮。context: FileTabContext。 */
    readonly headerActions: "file-viewer.header-actions";
};
export declare const FILE_VIEWER_EVENTS: {
    /** 在多标签栏里新建一个独立的单文件差异标签页（从右侧 Git 面板或改动面板右键打开）。 */
    readonly openDiffTab: "file-viewer/open-diff-tab";
};
export interface OpenDiffTabRequest {
    path: string;
    repoId?: string;
    repoName?: string;
    commitHash?: string;
    rootId?: string;
    scope?: "uncommitted" | "branch";
    additions?: number;
    deletions?: number;
    binary?: boolean;
    /**
     * 直接给出要看的 diff 原文（对话里某一次编辑对这个文件的改动）：标签页就显示它，不再去 Git / 工作区取，
     * 文件后来被改掉、删掉也照样看得到。
     */
    inlineDiff?: string;
}
declare module "cordis" {
    interface Events {
        "file-viewer/open-diff-tab"(groupId: string, request: OpenDiffTabRequest): void;
    }
}
export interface FilePreviewProps {
    /** 标签切到后台时暂停媒体。 */
    active?: boolean;
    /** 文件所在的工作根（会话产物这类不在工作区里的内容没有）。 */
    root?: WorkspaceRoot;
    /** 相对工作根、用 `/` 分隔（没有工作根时是文件名）。 */
    path: string;
    content: FileContent;
    /** 要跳到的行（回复里带行号的文件引用）；按行画的预览器（代码）用，focusKey 变了再跳一次。 */
    focusLine?: number;
    focusKey?: unknown;
}
export interface FilePreviewerEntry {
    /** 同 id 后登记的取代先登记的。 */
    id: string;
    /** 按 order 从小到大问 match，第一个认的画。 */
    order?: number;
    match: (path: string, content: FileContent) => boolean;
    /** 画出来的样子和原文不同（Markdown、SVG）：表头有「显示原文」，打开后按代码画原文。 */
    rendered?: boolean;
    /** 占满整块、自己滚动（HTML 页面）：外面不再给它留按内容长高的容器。 */
    fill?: boolean;
    render: (props: FilePreviewProps) => React.ReactNode;
}
export interface FileQuickListArgs {
    root: WorkspaceRoot;
    /** 当前打开的文件（相对工作根）。 */
    path: string;
    /** 标签页组 = 会话 id。 */
    conversationId: string;
}
export interface FileQuickListEntry {
    id: string;
    order?: number;
    /** 这一组的小标题。 */
    label: LabelText;
    /**
     * 列哪些文件（React hook：每组一个组件，钩子顺序不会乱）。相对工作根的路径，新的 / 要紧的在前；
     * 列多少由它自己定。
     */
    useFiles: (args: FileQuickListArgs) => readonly string[];
}
/** 表头插槽的上下文。 */
export interface FileTabContext {
    groupId: string;
    tabId: string;
    root: WorkspaceRoot;
    path: string;
    /** 正在看的版本（还没读到时 undefined）。 */
    content: FileContent | undefined;
}
