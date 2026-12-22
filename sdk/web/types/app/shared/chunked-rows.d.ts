import * as React from "react";
/**
 * rowEstimate = 每行估多高。行高差得多（一项是一整组、里面几十上百行）时给 itemEstimate：按估出来的高度切块，
 * 一块大约 CHUNK × ROW_ESTIMATE 那么高，而不是固定 40 项（40 组 × 每组上百行就又是几千行挂在一块里）。
 */
export declare function ChunkedRows<T>({ items, render, className, rowEstimate, itemEstimate, lazy, }: {
    items: readonly T[];
    render: (item: T) => React.ReactNode;
    className?: string;
    rowEstimate?: number;
    itemEstimate?: (item: T) => number;
    /**
     * 连第一块也等它进了可见范围再画（行不多时整串当一块）。给「一下子会有很多份同时出现」的地方用：侧栏「全部展开」
     * 两百个工程时，视口外那些工程展开出来的会话就不挂——不然几十个工程各挂一块、一千多行重组件在同一帧里同步挂上去。
     */
    lazy?: boolean;
}): React.JSX.Element;
