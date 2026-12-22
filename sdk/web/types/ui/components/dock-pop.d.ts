import * as React from "react";
/**
 * composer 上方那一族「停靠浮层」（子代理 / 后台命令 / 计划任务面板、导入提示
 * / 接管锁 / 草稿错误提示条）的进出场容器（D1）。
 *
 * - `open` 为真：挂载 children，`data-state="open"` 播进场（淡入 + 自下而上
 *   4px + 0.98 预缩放，150ms，与下拉菜单同口径；CSS 在 styles/components.css 的
 *   `.vtl-dock-pop`）。
 * - `open` 变假：不立刻卸载——`data-state="exiting"` 播 150ms 淡出，期间渲染的
 *   是**变假前最后一帧的 children**（父层此时多半已经把 children 传成 null），
 *   然后才真正卸载。
 * - 完全关闭后渲染 `fallback`（给「提示条与计划批准条互斥占同一个槽」用）。
 *
 * 只包一层 div，不带任何外观：宽度 / 边距 / 阴影仍由被包的面板自己决定。
 */
export declare function DockPop({ open, children, className, exitMs, fallback, }: {
    open: boolean;
    children?: React.ReactNode;
    className?: string;
    /** 退场时长，须与 CSS 的 `--motion-duration-quick`（150ms）同步。 */
    exitMs?: number;
    /** 完全关闭后渲染的内容（可选）。 */
    fallback?: React.ReactNode;
}): React.JSX.Element;
