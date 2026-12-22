import * as React from "react";
export type SplitSide = "left" | "right" | "top" | "bottom";
/** 全局统一长按触发阈值（420ms）：彻底防止触控板轻点或双指微滑误触发拖拽。 */
export declare const LONG_PRESS_MS = 420;
export declare const LONG_PRESS_MOVE_TOLERANCE_PX = 6;
export interface RectBox {
    left: number;
    top: number;
    width: number;
    height: number;
}
export declare function isPointInRect(x: number, y: number, r: DOMRect | RectBox, padX?: number, padY?: number): boolean;
export declare function toRectBox(r: DOMRect | RectBox): RectBox;
/**
 * 计算目标矩形 `rect` 在外层圆角容器 `containerRect`（带描边与四角的圆角半径）内部时，
 * 四个角（左上 / 右上 / 右下 / 左下）各自应取的精确匹配圆角半径：
 *   · 紧贴外层圆角容器内边缘的角 → `max(0, 外圆角 - 描边宽)`（严丝合缝贴合圆角）；
 *   · 位于分屏内缝或分割线旁的角 → `0px`（严丝合缝直角）。
 */
export declare function computeMatchedCornerRadiiFromBoxes(rect: RectBox, containerRect: RectBox, borders: {
    top: number;
    right: number;
    bottom: number;
    left: number;
}, radii: {
    tl: number;
    tr: number;
    br: number;
    bl: number;
}, tolerance?: number): string;
/** 根据 DOM 中的 `[data-stage-card]`（或最近圆角宿主容器）测量 `rect` 的四角圆角半径。 */
export declare function measureMatchedStageRadii(rect: RectBox, anchorEl: HTMLElement | null): string;
/** 按对角线四分区判定指针落在矩形的左 / 右 / 上 / 下哪一侧。 */
export declare function computeQuadrantSplitSide(clientX: number, clientY: number, paneRect: RectBox): SplitSide;
/** 计算矩形在给定分屏方向上的半幅预览框几何矩形。 */
export declare function computeSplitPreviewRect(paneRect: RectBox, side: SplitSide): RectBox;
/**
 * 收集文件夹 `folderId` 自身及其全部嵌套后代文件夹 ID（用于拖拽文件夹时阻止拖入自身/子孙造成环路）。
 */
export declare function collectFolderSubtreeIds(folderId: string, folders: ReadonlyArray<{
    id: string;
    parentFolderId?: string;
}>): Set<string>;
/**
 * 计算把 `draggedId` 插入 `siblings` 中 `targetId` 前/后之后需要更新的 `sortOrder` 映射（纯函数）。
 */
export declare function computeReorderedSortOrders(siblings: ReadonlyArray<{
    id: string;
    sortOrder?: number;
}>, draggedId: string, targetId: string | null, placement: "before" | "after"): Array<{
    id: string;
    sortOrder: number;
}>;
/** 测量某个元素贴合 `[data-stage-card]` 内圆角的响应式 Hook。 */
export declare function useStageMatchedRadius<T extends HTMLElement>(active?: boolean): {
    ref: React.RefObject<T | null>;
    radius: string;
};
