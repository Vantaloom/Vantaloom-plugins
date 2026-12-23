import "cordis"
import type * as React from "react";
import type { RectBox } from "@vantaloom/plugin-sdk/shared/workbench-drag";
export declare const DRAG_SERVICE = "drag";
export declare const DROP_TARGETS = "drag-drop.targets";
/** 文件夹树落点（会话树 "conversations" / 终端树 "terminals" / 未来其它树）的作用域标识。 */
export type DragSidebarScope = string;
export declare const FOLDER_TREE_DRAG_ATTRS: {
    readonly sidebar: "data-vtl-drag-sidebar";
    readonly rowId: "data-vtl-drag-row";
    readonly rowKind: "data-vtl-drag-row-kind";
    readonly rowSection: "data-vtl-drag-section";
    readonly rowFolder: "data-vtl-drag-parent-folder";
    readonly folderBox: "data-vtl-drop-folder-box";
    readonly folderHeader: "data-vtl-drop-folder";
    readonly folderName: "data-vtl-drop-folder-name";
};
export type FolderTreeDropData = {
    kind: "folder";
    scope: DragSidebarScope;
    folderId: string;
    folderName: string;
    rect: RectBox;
} | {
    kind: "reorder";
    scope: DragSidebarScope;
    rowKind: "item" | "folder";
    targetId: string;
    placement: "before" | "after";
    section: string;
    folderId: string;
} | {
    kind: "outside-folder";
    scope: DragSidebarScope;
};
/** 兼容命名别名。 */
export type SidebarDropTarget = FolderTreeDropData;
export declare function folderTreeTargetId(scope: DragSidebarScope): string;
export declare function asFolderTreeDrop(hit: WorkbenchDropHit, scope?: DragSidebarScope): FolderTreeDropData | null;
export declare function folderTreeHitKey(target: FolderTreeDropData): string;
export interface WorkbenchDragPayload {
    id: string;
    title: string;
    subtitle?: string;
    /** 可选由发起方直接提供的前置图标节点（优先于 iconKind 预设）。 */
    icon?: React.ReactNode;
    iconKind?: "dot-live" | "dot-idle" | "folder" | "split" | "file" | "git";
    running?: boolean;
    /** 所属文件夹树作用域（匹配 folderTreeDropTarget(scope)）。 */
    sidebarScope?: DragSidebarScope;
    sidebarNodeKind?: "item" | "folder";
    section?: string;
    folderId?: string;
    pinned?: boolean;
    archived?: boolean;
    /** 拖拽文件夹时禁止迁入的文件夹集合（自身及全部后代文件夹，防止循环嵌套）。 */
    forbiddenFolderIds?: ReadonlySet<string>;
    /** 文件夹树内部落位回调（移入文件夹 / 移出文件夹 / 行间让位排序）。 */
    onDropInSidebar?: (target: FolderTreeDropData) => void;
}
export type DropGhostEffect = {
    kind: "magnet";
    rect: RectBox;
} | {
    kind: "accept";
};
export interface DropBadge {
    icon: React.ReactNode;
    label: string;
}
export interface WorkbenchDropHit<TData = unknown> {
    /** 命中的 DropTargetEntry.id；未命中时为 "none"。 */
    targetId: string;
    /** 同一落点内区分具体子目标的稳定键（节流重渲染）；未命中时为 "none"。 */
    key: string;
    /** 落点返回的自定义数据。 */
    data: TData;
    /** 幽灵卡视觉反馈：magnet = 吸向文件夹左上角；accept = 放大高亮接住。 */
    ghost?: DropGhostEffect;
}
export interface DropHitResult<TData = unknown> {
    key: string;
    data: TData;
    ghost?: DropGhostEffect;
}
export interface DropTargetEntry<TData = unknown, TPrepared = unknown> {
    id: string;
    /** 命中优先级（越小越先测：10 输入框 → 20 文件夹树 → 30 终端分屏 → 40 标签页区）。 */
    order: number;
    /** 当前拖拽项是否可被此落点处理。 */
    accepts: (item: WorkbenchDragPayload) => boolean;
    /** 起拖与每帧移动时预测量（如测量候选窗格矩形），signature 变化时触发快照通知。 */
    prepare?: (item: WorkbenchDragPayload) => {
        state: TPrepared;
        signature: string;
    };
    /** 坐标命中判定。 */
    hitTest: (clientX: number, clientY: number, item: WorkbenchDragPayload, prepared: TPrepared | undefined) => DropHitResult<TData> | null;
    /** 松手提交落位。 */
    drop: (item: WorkbenchDragPayload, data: TData) => void;
    /** 命中时幽灵卡右侧显示的小标。 */
    badge?: (item: WorkbenchDragPayload, data: TData) => DropBadge | null;
    /** 拖拽激活且 accepts(item) 为真时在全屏拖拽层渲染的附加装饰。 */
    renderDecorations?: (params: {
        item: WorkbenchDragPayload;
        prepared: TPrepared | undefined;
        activeHit: WorkbenchDropHit<TData> | null;
    }) => React.ReactNode;
}
export type AnyDropTargetEntry = DropTargetEntry<any, any>;
export declare function evaluateDropTargets(targets: readonly AnyDropTargetEntry[], clientX: number, clientY: number, item: WorkbenchDragPayload, cachedPrepare?: {
    preparedByTarget: Readonly<Record<string, unknown>>;
    preparedSignature: string;
}): {
    hit: WorkbenchDropHit;
    preparedByTarget: Readonly<Record<string, unknown>>;
    preparedSignature: string;
};
export interface WorkbenchDragSnapshot {
    active: boolean;
    item: WorkbenchDragPayload | null;
    initialWidth: number;
    grabOffsetX: number;
    grabOffsetY: number;
    startX: number;
    startY: number;
    hit: WorkbenchDropHit;
    preparedByTarget: Readonly<Record<string, unknown>>;
    preparedSignature: string;
}
export type WorkbenchGhostMoveListener = (clientX: number, clientY: number, hit: WorkbenchDropHit) => void;
export interface DragService {
    getSnapshot(): WorkbenchDragSnapshot;
    getPointer(): {
        x: number;
        y: number;
    };
    shouldSuppressClick(): boolean;
    start(params: {
        item: WorkbenchDragPayload;
        clientX: number;
        clientY: number;
        rowRect: DOMRect | RectBox;
    }): void;
    cancel(): void;
    subscribe(listener: () => void): () => void;
    subscribeGhostMove(listener: WorkbenchGhostMoveListener): () => void;
}
export declare const IDLE_DROP_HIT: WorkbenchDropHit<null>;
export declare const IDLE_DRAG_SNAPSHOT: WorkbenchDragSnapshot;
declare module "cordis" {
    interface Context {
        drag: DragService;
    }
}
