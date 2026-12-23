import "../../../../../ambient"
import "cordis"
import type * as React from "react";
import type { LabelText } from "@vantaloom/workbench-kernel";
import type { FileChange, WorkspaceRoot } from "../workspace-files/api";
/** 缝：文件面板整块。 */
export declare const FILES_PANEL_SEAM = "companion.panel.files";
export declare const FILE_NODE_ACTIONS = "companion.files.node-actions";
export declare const FILES_SLOTS: {
    /** 搜索框右边的按钮。context: FilesToolbarContext。 */
    readonly toolbar: "companion.files.toolbar";
};
export interface FilesToolbarContext {
    conversationId: string | null;
    root: WorkspaceRoot | undefined;
}
export interface FileNodeActionContext {
    root: WorkspaceRoot;
    /** 相对工作根的路径（根本身是 ""）。 */
    path: string;
    name: string;
    isFolder: boolean;
    /** 这一项在当前来源里的变更（没有就 undefined）。 */
    change?: FileChange;
    conversationId: string | null;
}
export interface FileNodeActionEntry {
    id: string;
    order?: number;
    label: LabelText;
    icon?: React.ComponentType<{
        className?: string;
    }>;
    /** 只对某些项显示（不写 = 都显示）。 */
    when?: (target: FileNodeActionContext) => boolean;
    run: (target: FileNodeActionContext) => void;
}
export declare const FILES_EVENTS: {
    /** 在「文件」卡片里定位到这一项（打开卡片、展开上面的文件夹、选中它）。路径相对工作根，或带工作根的完整路径。 */
    readonly reveal: "companion-files/reveal";
};
declare module "cordis" {
    interface Events {
        "companion-files/reveal"(path: string): void;
    }
}
