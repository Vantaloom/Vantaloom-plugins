import type { Size } from "./image-view";
export declare function formatBytes(bytes: number): string;
/** 格式名：扩展名大写（clip.MKV → MKV）；没有扩展名用 MIME 的子类型（video/webm → WEBM）。 */
export declare function mediaFormatLabel(name: string, mime?: string): string;
/** 只有 viewBox、没写宽高的 SVG 按这个宽显示（和 v3 原来的图片框同值）。 */
export declare const SIZELESS_SVG_WIDTH = 480;
/**
 * SVG 原文的固有尺寸：根元素写了绝对宽高（px 或不带单位）就用它；只有一个就按 viewBox 的比例补另一个；都没有、只有
 * viewBox 时宽按 SIZELESS_SVG_WIDTH、高按比例。什么都没有给 undefined（交给浏览器量）。
 */
export declare function svgIntrinsicSize(text: string): Size | undefined;
