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
