import * as React from "react";
/** key 变了之后的 ms 毫秒内返回 true（变的那一次渲染就返回 true，过渡和新尺寸同一次提交）。 */
export declare function useAnimateOnChange(key: string, ms: number): boolean;
/**
 * 叠放形态什么时候生效：放不下（cramped）且（收起动画已经走完，或者正要叠着显示）。
 * 一开始就放不下的（刷新时窗口就窄）直接是叠放形态，不演收起。
 *
 * 换成叠放形态的那一次渲染不能带过渡（见 useJustTurnedOn）：内容原本「不透明、可见、被收成 0 宽的格子
 * 裁着」，换成不受裁剪的浮层时若带着透明度 / visibility 的过渡，会整块全宽露一帧再淡出（2026-12-01 实锤）。
 */
export declare function useLaggedOverlay(cramped: boolean, peek: boolean, delayMs: number): boolean;
/** flag 刚从 false 变成 true 的那一次（及同一次提交里的重渲染）返回 true。 */
export declare function useJustTurnedOn(flag: boolean): boolean;
/**
 * 叠着临时看的浮层：指针移到浮层、触发它的按钮（`data-peek-anchor` 含 anchor 的元素）和开着的菜单之外
 * delayMs 毫秒就收（onDismiss）。到点现查挽留条件：浮层里的输入框正聚焦着（输入法候选窗会让浏览器以为
 * 指针离开了）、有菜单 / 弹窗开着。一开始当指针在里面（多半刚点了触发按钮；键盘打开的，指针一动就判）。
 */
export declare function usePeekDismiss({ active, surfaceRef, anchor, onDismiss, delayMs, }: {
    active: boolean;
    surfaceRef: React.RefObject<HTMLElement | null>;
    anchor?: string;
    onDismiss: () => void;
    delayMs?: number;
}): void;
