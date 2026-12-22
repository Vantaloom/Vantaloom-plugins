import * as React from "react";
/**
 * 展开 / 收起的高度动画：开 250ms、收 150ms（开合不对称，docs/ui-standards.md §6）。
 * 收起时里面的东西不能被 Tab 键选到；收起的过渡走完就不再渲染（一开始就收着的从不渲染）——新标签页「还有 N 个」
 * 后面藏着几千个 PR 时，收着也全挂着就是四万个节点（压测实测）。
 */
export declare function Reveal({ open, children }: {
    open: boolean;
    children: React.ReactNode;
}): React.JSX.Element;
