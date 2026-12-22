import type { SplitSide } from "./workbench-drag";
export type { SplitSide };
export type SplitDirection = "row" | "col";
export type SplitTreeNode = {
    kind: "leaf";
    sessionId: string;
} | {
    kind: "branch";
    id: string;
    /** "row" = 左右并排；"col" = 上下叠排。 */
    direction: SplitDirection;
    /** first 子树占的百分比比例（0.15 ~ 0.85）。 */
    ratio: number;
    first: SplitTreeNode;
    second: SplitTreeNode;
};
/** 按树的中序遍历返回所有叶子 sessionId（无重复）。 */
export declare function listSplitSessionIds(node: SplitTreeNode | null | undefined): string[];
/** 把一组线性并排的 ID 与比例构造为从左到右的分屏树。 */
export declare function buildRowSplitTree(members: readonly string[], sizes?: readonly number[]): SplitTreeNode | null;
/** 从分屏树中移除指定的一个或多个叶子；若某分支只剩一侧则自动折叠为该侧子树。 */
export declare function removeSessionsFromTree(node: SplitTreeNode | null, removeIds: ReadonlySet<string>): SplitTreeNode | null;
/** 仅保留 `aliveIds` 中仍然存活的叶子。 */
export declare function pruneSplitTree(node: SplitTreeNode | null, aliveIds: ReadonlySet<string>): SplitTreeNode | null;
/**
 * 在目标叶子 `targetSessionId` 的指定方位（left / right / top / bottom）插入 `addedSessionIds` 形成二维自定义分屏。
 * 若 `addedSessionIds` 原本已在同一棵树的其他位置，会先从原位摘出再拼到新方位（支持分屏内拖拽重排布局）。
 */
export declare function splitTreeAtLeaf(root: SplitTreeNode, targetSessionId: string, addedSessionIds: readonly string[], side: SplitSide, maxLeaves?: number): SplitTreeNode;
/** 更新某个分屏分支节点的分割比例（限制在 0.15 ~ 0.85）。 */
export declare function updateSplitBranchRatio(node: SplitTreeNode, branchId: string, ratio: number): SplitTreeNode;
/** 在分屏树中将 `sessionId` 与前一个（-1）或后一个（1）叶子交换位置。 */
export declare function swapAdjacentSplitLeaves(node: SplitTreeNode, sessionId: string, direction: -1 | 1): SplitTreeNode;
