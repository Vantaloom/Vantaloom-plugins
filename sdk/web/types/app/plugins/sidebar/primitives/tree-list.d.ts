import * as React from "react";
import { type DragSidebarScope } from "@vantaloom/plugin-sdk/plugins/drag-drop/api";
/** 行里圆点中心的 x（行左内边距 12 + 圆点半径 3）。 */
export declare const TREE_DOT_X = 15;
/** 文件夹行里文件夹图标中心的 x（行左内边距 12 + 图标半宽 8）。 */
export declare const FOLDER_ANCHOR_X = 20;
export interface TreeNode {
    key: string;
    /** 这一行（会话行 / 文件夹行 / 工程行 / 别的）。 */
    row: React.ReactNode;
    /** 行里锚点（圆点 / 图标）中心的 x 与半高：连到子项的线从锚点下沿起笔。 */
    anchorX: number;
    anchorHalf: number;
    children?: TreeNode[];
    /** 给了就是可折叠节点：子项放进展开动画里。 */
    open?: boolean;
    /** 展开了却没有子项时显示的一行灰字（比如空文件夹）。 */
    emptyText?: string;
    /** 若此节点是一个可投递文件夹/分屏组：整块（头 + 内部全部子条目）在命中时包上不越界的内嵌蓝色框。 */
    dropFolder?: {
        scope: DragSidebarScope;
        id: string;
    };
    /** 若此节点参与侧栏行间自动让位：落点在它前/后时平滑撑开空隙让位，不画蓝色插入线。 */
    makeWaySlot?: {
        scope: DragSidebarScope;
        rowKind: "item" | "folder";
        id: string;
        section: string;
        folderId: string;
    };
}
/** 文件树：每个节点一行，子项缩进，由父节点用一条路径连到每个子项的锚点。顶层节点多了按块渲染（ChunkedRows）。 */
export declare function TreeList({ nodes, gapClassName, }: {
    nodes: TreeNode[];
    gapClassName?: string;
}): React.JSX.Element;
