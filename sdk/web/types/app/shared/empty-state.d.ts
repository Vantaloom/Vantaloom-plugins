import * as React from "react";
/**
 * 工作台空状态扩展缝（列表为空、筛选无匹配、面板尚无内容、画布空白占位等）。
 * 默认渲染极简居中徽标与文案；品牌视觉插件可通过 `ctx.ui.override(EMPTY_SEAMS.region, ...)`
 * 接管为 Vantaloom `voo` 静息微循环动画，停用插件后无需刷新自动回退默认实现。
 */
export declare const EMPTY_SEAMS: {
    readonly region: "empty.region";
};
export interface EmptyRegionProps {
    title?: React.ReactNode;
    description?: React.ReactNode;
    action?: React.ReactNode;
    compact?: boolean;
    className?: string;
}
export declare function DefaultEmptyState({ title, description, action, compact, className, }: EmptyRegionProps): React.JSX.Element;
export declare function EmptyState(props: EmptyRegionProps): React.JSX.Element;
