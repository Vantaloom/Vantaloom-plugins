import * as React from "react";
import { type LucideIcon } from "lucide-react";
/** 舞台的色调：surface = 标签页里（随主题）；overlay = 黑底（灯箱、视频）。 */
export type MediaTone = "surface" | "overlay";
/** 加载多久还没好才出转圈（快的不闪一下）。 */
export declare const SPINNER_DELAY_MS = 150;
/** 底部居中悬浮的药丸。visible=false 时 150ms 淡出、下沉 4px、不吃指针。 */
export declare function MediaToolbar({ visible, className, children, ...rest }: {
    visible?: boolean;
    className?: string;
    children: React.ReactNode;
} & Omit<React.HTMLAttributes<HTMLSpanElement>, "className" | "children">): React.JSX.Element;
/** 药丸里的圆形图标钮：提示气泡带快捷键；pressed = 开着的状态（适应窗口）。 */
export declare function MediaButton({ label, shortcut, onClick, disabled, pressed, className, children, }: {
    label: string;
    shortcut?: string;
    onClick: () => void;
    disabled?: boolean;
    pressed?: boolean;
    className?: string;
    children: React.ReactNode;
}): React.JSX.Element;
/** 药丸里写字的钮（百分比、倍速）。 */
export declare const MEDIA_TEXT_BUTTON_CLASS = "vtl-press h-7 shrink-0 rounded-full px-1.5 text-label text-muted-foreground tabular-nums hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none disabled:pointer-events-none disabled:opacity-40";
export declare function MediaDivider(): React.JSX.Element;
/** 左上角的低调小胶囊（宽高 · 大小、「没有画面」）。 */
export declare function MediaBadge({ tone, children }: {
    tone: MediaTone;
    children: React.ReactNode;
}): React.JSX.Element;
/** 正中的转圈：挂上 150ms 后才出现（快的不闪）。 */
export declare function MediaSpinner({ label, tone }: {
    label: string;
    tone: MediaTone;
}): React.JSX.Element | null;
/**
 * 加载 / 播放失败：照实写什么坏了（标题）、是什么（名字 · 格式 / 原因）、浏览器给的原文；下面是宿主给的按钮。不换别的方式兜底。
 */
export declare function MediaFailure({ icon: Icon, title, detail, message, actions, tone, }: {
    icon: LucideIcon;
    title: string;
    detail?: string;
    message?: string;
    actions?: React.ReactNode;
    tone: MediaTone;
}): React.JSX.Element;
/** 用浏览器的下载管线存下来（blob: / data: 与同源地址；跨源地址在新标签页打开，不把工作台导航走）。 */
export declare function downloadMedia(src: string, name: string): void;
/** 事件的目标 → keyBelongsToControl 要的那几个属性。 */
export declare function controlOf(target: EventTarget | null): {
    tagName: string;
    role: string | null;
    isContentEditable: boolean;
} | null;
/** 门户里的事件在 React 树上会冒泡回宿主（缩略图的 onClick 又把灯箱打开）：挂在门户内容的最外层，拦住常见的几种。 */
export declare const STOP_REACT_BUBBLING: Pick<React.HTMLAttributes<HTMLElement>, "onClick" | "onDoubleClick" | "onPointerDown" | "onPointerUp" | "onPointerMove" | "onMouseDown" | "onMouseUp" | "onContextMenu" | "onKeyDown" | "onKeyUp" | "onWheel">;
