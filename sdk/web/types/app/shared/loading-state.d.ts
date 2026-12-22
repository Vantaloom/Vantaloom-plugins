import * as React from "react";
/**
 * 大骨架区域（主会话画布、各类标签页正文、伴随面板初载）的加载扩展缝。
 * 默认使用极简文字 + 进度条；品牌流体图标等视觉插件可通过 `ctx.ui.override(LOADING_SEAMS.region, ...)` 接管，
 * 停用插件后无需刷新自动退回默认实现。
 */
export declare const LOADING_SEAMS: {
    readonly region: "loading.region";
};
export interface RegionLoadingProps {
    label: string;
    detail?: string;
    loaded?: number;
    total?: number;
    showBar?: boolean;
    delayMs?: number;
    className?: string;
}
export declare function useDelayedReveal(delayMs: number): boolean;
export declare function LoadingProgressBar({ loaded, total, className, }: {
    loaded?: number;
    total?: number;
    className?: string;
}): React.JSX.Element;
/**
 * 零布局位移的顶边细加载条：常驻绝对定位在父容器（需 `relative`）顶部，以透明度显隐，
 * 绝不把下方文件树、表格或历史行向下推挤再弹回。
 */
export declare function OverlayLoadingBar({ active, loaded, total, className, }: {
    active: boolean;
    loaded?: number;
    total?: number;
    className?: string;
}): React.JSX.Element;
export declare function DefaultPanelLoadingState({ label, detail, loaded, total, showBar, delayMs, compact, className, }: RegionLoadingProps & {
    compact?: boolean;
}): React.JSX.Element;
export declare function PanelLoadingState({ label, detail, loaded, total, showBar, delayMs, compact, className, }: RegionLoadingProps & {
    compact?: boolean;
}): React.JSX.Element;
export declare function CodeDiffSkeleton({ label, detail, loaded, total, lines, delayMs, compact, className, }: {
    label: string;
    detail?: string;
    loaded?: number;
    total?: number;
    lines?: number;
    delayMs?: number;
    compact?: boolean;
    className?: string;
}): React.JSX.Element;
