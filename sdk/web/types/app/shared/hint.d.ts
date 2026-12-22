import * as React from "react";
export type HintSide = "top" | "right" | "bottom" | "left";
export type HintAlign = "start" | "center" | "end";
export interface HintProps {
    /** 提示文字（为空或 undefined 时不弹出）。 */
    label?: React.ReactNode;
    /** 快捷键（淡色等宽显示在名字右侧）。 */
    shortcut?: string;
    /** 出现在不挡内容的那一侧（默认 top；顶栏用 bottom、左轨用 right、右轨用 left）。 */
    side?: HintSide;
    align?: HintAlign;
    sideOffset?: number;
    /** 为 true 时暂时不弹（例如对应的菜单 / 弹层正打开着）。 */
    disabled?: boolean;
    className?: string;
    children: React.ReactElement;
}
export declare function Hint({ label, shortcut, side, align, sideOffset, disabled, className, children, }: HintProps): React.JSX.Element;
/**
 * 锚在任意元素上的提示（L56）：给套不上 <Hint> 的地方用——contentEditable 里用 DOM 拼出来的 token 之类。
 * anchor 变成某个元素后等 delayMs 再弹（与全局 Tooltip 的 200ms 一致），变回 null 立刻收；元素已经不在文档里就不弹。
 * 气泡样式与 <Hint> 相同。
 */
export declare function AnchoredHint({ anchor, label, side, sideOffset, delayMs, }: {
    anchor: HTMLElement | null;
    label?: React.ReactNode;
    side?: HintSide;
    sideOffset?: number;
    delayMs?: number;
}): React.JSX.Element;
