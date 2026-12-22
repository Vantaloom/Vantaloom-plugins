import * as React from "react";
import { type Insets, type Rect, type Size } from "./image-view";
import { type MediaTone } from "./media-chrome";
export type ImageViewerAction = "download" | "copy";
/** 给灯箱用的把手：图片现在在视口里的矩形（缩回缩略图用）、把焦点给查看器。 */
export interface ImageViewerHandle {
    imageRect(): Rect | null;
    focus(): void;
}
export interface ImageViewerProps {
    src: string;
    name: string;
    /** 文件大小（字节），写在左上角。 */
    byteSize?: number;
    mime?: string;
    /** 只有 viewBox 的 SVG 量不出固有尺寸：宿主按原文算好给（media-format.ts 的 svgIntrinsicSize）。 */
    intrinsicSize?: Size;
    /** 药丸里多放的动作（宿主表头已经有的就别给，§12 同一功能只放一处）。 */
    actions?: readonly ImageViewerAction[];
    /** 透明部分画棋盘格。 */
    checker?: boolean;
    /** 左上角写「宽 × 高 · 大小」。 */
    info?: boolean;
    tone?: MediaTone;
    /** 四边留给别的东西的位置（工具条、灯箱顶栏）：适应与平移都按扣掉之后的框算。 */
    insets?: Insets;
    /** 图片出现的方式：fade = 250ms 淡入；instant = 直接出现（灯箱自己做长出来的动画）。 */
    reveal?: "fade" | "instant";
    /** 点在图片外面（按下到抬起没拖动）：灯箱用来关闭。 */
    onBackdropClick?: () => void;
    /** 图片解码完、第一次要画出来之前（同一帧）：原始尺寸与它在视口里的矩形。 */
    onReady?: (info: {
        natural: Size;
        rect: Rect;
    }) => void;
    /** 图片那一层（灯箱给它挂长出来 / 缩回去的动画）。 */
    layerRef?: React.Ref<HTMLDivElement>;
    layerClassName?: string;
    /** 工具条额外的类（灯箱的淡入淡出）。 */
    chromeClassName?: string;
    handleRef?: React.Ref<ImageViewerHandle>;
    /** 加载失败时失败面板下面的按钮（产物：在文件浏览器中定位 / 用系统程序打开）。 */
    errorActions?: React.ReactNode;
    className?: string;
}
/** 标签页里：四边 16，底部再给工具条留出 12 + 36 + 8。 */
export declare const TAB_INSETS: Insets;
export declare function ImageViewer({ src, name, byteSize, mime, intrinsicSize, actions, checker, info, tone, insets, reveal, onBackdropClick, onReady, layerRef, layerClassName, chromeClassName, handleRef, errorActions, className, }: ImageViewerProps): React.JSX.Element;
