import * as React from "react";
import { type MediaErrorKind } from "./video-playback";
export interface Playback {
    paused: boolean;
    ended: boolean;
    currentTime: number;
    duration: number;
    buffered: number;
    volume: number;
    muted: boolean;
    rate: number;
    seeking: boolean;
    /** 等数据（缓冲）。 */
    waiting: boolean;
    /** 播过（第一次 playing 之后）。 */
    started: boolean;
    /** 元数据到了但画面宽高是 0：画面编码解不了或只有声音。 */
    pictureless: boolean;
    /** 放不了：种类与浏览器给的原文（照实显示，不换别的方式播）。 */
    error: {
        kind: MediaErrorKind;
        message: string;
    } | null;
    pip: boolean;
}
/** 换了 src 从头来；挂监听之前就已经出错的（极快失败）也认出来。 */
export declare function useVideoPlayback(videoRef: React.RefObject<HTMLVideoElement | null>, src: string): Playback;
