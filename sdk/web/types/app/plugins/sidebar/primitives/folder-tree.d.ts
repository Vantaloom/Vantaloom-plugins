import * as React from "react";
import { type DragSidebarScope, type WorkbenchDragPayload } from "@vantaloom/plugin-sdk/plugins/drag-drop/api";
import { type TreeNode } from "./tree-list";
/** 文件夹节点：文件夹行 + 成员（可折叠，支持嵌套与长按拖拽）。 */
export declare function folderTreeNode({ id, name, parentFolderId, scope, open, onToggle, onRename, onDelete, onCreateSubfolder, buildDragPayload, members, count, }: {
    id: string;
    name: string;
    parentFolderId?: string;
    /** 属于哪棵文件夹树（folderTreeDropTarget 登记的那个）。 */
    scope: DragSidebarScope;
    open: boolean;
    onToggle: () => void;
    onRename?: (newName: string) => void;
    onDelete?: () => void;
    onCreateSubfolder?: () => void;
    buildDragPayload?: () => WorkbenchDragPayload | null;
    members: TreeNode[];
    count: number;
}): TreeNode;
export declare function FolderRow({ id, name, parentFolderId, scope, count, open, onToggle, onRename, onDelete, onCreateSubfolder, buildDragPayload, }: {
    id?: string;
    name: string;
    parentFolderId?: string;
    scope: DragSidebarScope;
    count: number;
    open: boolean;
    onToggle: () => void;
    onRename?: (newName: string) => void;
    onDelete?: () => void;
    onCreateSubfolder?: () => void;
    buildDragPayload?: () => WorkbenchDragPayload | null;
}): React.JSX.Element;
