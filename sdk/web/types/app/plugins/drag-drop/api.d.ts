import * as React from "react";
import { asFolderTreeDrop, DRAG_SERVICE, type DragService, type DragSidebarScope, DROP_TARGETS, type DropBadge, type DropGhostEffect, type DropHitResult, type DropTargetEntry, FOLDER_TREE_DRAG_ATTRS, type FolderTreeDropData, folderTreeHitKey, folderTreeTargetId, IDLE_DRAG_SNAPSHOT, IDLE_DROP_HIT, type SidebarDropTarget, type WorkbenchDragPayload, type WorkbenchDragSnapshot, type WorkbenchDropHit } from "./extension-points";
import { folderTreeDropTarget } from "./folder-tree-target";
export { collectFolderSubtreeIds, computeReorderedSortOrders } from "./folder-tree-order";
export { asFolderTreeDrop, DRAG_SERVICE, type DragService, type DragSidebarScope, DROP_TARGETS, type DropBadge, type DropGhostEffect, type DropHitResult, type DropTargetEntry, FOLDER_TREE_DRAG_ATTRS, type FolderTreeDropData, folderTreeDropTarget, folderTreeHitKey, folderTreeTargetId, IDLE_DRAG_SNAPSHOT, IDLE_DROP_HIT, type SidebarDropTarget, type WorkbenchDragPayload, type WorkbenchDragSnapshot, type WorkbenchDropHit, };
export declare function useDragService(): DragService | undefined;
export declare function useWorkbenchDragSnapshot(): WorkbenchDragSnapshot;
/** 代替模块级 shouldSuppressWorkbenchClick()：读取当前 Cordis 上下文中的 DragService 点击抑制锁。 */
export declare function useDragClickGuard(): () => boolean;
/**
 * 统一长按拖拽绑定 Hook（420ms 长按触发，点按/滚动/右键立即取消，零触控板误触）。
 */
export declare function useLongPressDrag(options: {
    enabled?: boolean;
    getRowElement?: () => HTMLElement | null;
    ignoreSelector?: string;
    buildPayload: () => WorkbenchDragPayload | null;
}): (event: React.PointerEvent<HTMLElement>) => void;
