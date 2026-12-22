import * as React from "react";
export interface VideoPlayerProps {
    src: string;
    name: string;
    mime?: string;
    /** 一挂上就播（回复里点了占位卡之后）。 */
    autoPlay?: boolean;
    preload?: "none" | "metadata" | "auto";
    /** 控制条里放下载钮（宿主别处没有下载时）。 */
    download?: boolean;
    /** 放不了时失败面板下面的按钮（产物：在文件浏览器中定位 / 用系统程序打开）。 */
    errorActions?: React.ReactNode;
    /**
     * 宿主是否正显示着它（标签页：是不是当前标签）。从 true 变成 false 时正在放就暂停（12-16 用户定：切走自动暂停，
     * 不在看不见的地方继续出声）；切回来不自动续播。不给 = 一直算显示着。
     */
    active?: boolean;
    className?: string;
}
export declare function VideoPlayer({ src, name, mime, autoPlay, preload, download, errorActions, active, className, }: VideoPlayerProps): React.JSX.Element;
