import * as React from "react";
/**
 * 进度条。拖动期间由宿主暂停、跟手预览（onScrub 给时间），松手 onScrubEnd 跳过去并决定接着播不播。
 * smooth：在播放、没拖动时已播的那段跟着 timeupdate（约 4 次 / 秒）线性滑过去，不一格一格跳。
 */
export declare function VideoSeekBar({ label, duration, current, buffered, smooth, onScrubStart, onScrub, onScrubEnd, onStep, }: {
    label: string;
    duration: number;
    current: number;
    buffered: number;
    smooth: boolean;
    onScrubStart: () => void;
    onScrub: (time: number) => void;
    onScrubEnd: (time: number) => void;
    /** 获得焦点时的方向键：← / ↓ 后退、→ / ↑ 前进（秒数由宿主定）。 */
    onStep: (direction: 1 | -1) => void;
}): React.JSX.Element;
/** 音量条：拖动设音量（拖到 0 = 静音，拖上来自动取消静音）；获得焦点时方向键 ±10%（不让播放器拿去快进快退）。 */
export declare function VideoVolumeSlider({ label, volume, muted, onChange, }: {
    label: string;
    volume: number;
    muted: boolean;
    onChange: (volume: number) => void;
}): React.JSX.Element;
