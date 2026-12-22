export declare const PLAYBACK_RATES: readonly number[];
/** 播放中不动多久收起控制条（旧版同值）。 */
export declare const CONTROLS_IDLE_MS = 2000;
/**
 * 「m:ss」，超过一小时「h:mm:ss」。reference 是总时长：总时长过了一小时，当前时间也写成 h:mm:ss（两边对齐）。
 */
export declare function formatMediaTime(seconds: number, reference?: number): string;
export interface TimeRangesLike {
    length: number;
    start(index: number): number;
    end(index: number): number;
}
/** 覆盖当前播放点的那一段缓冲的末端（进度条上的浅色段）。 */
export declare function bufferedEnd(ranges: TimeRangesLike, current: number): number;
/** 指针在条上的位置 → 0–1。 */
export declare function pointerRatio(clientX: number, rect: {
    left: number;
    width: number;
}): number;
export declare function clampTime(time: number, duration: number): number;
/** 音量加减一步，夹在 0–1，取两位小数（0.1 + 0.2 不会变成 0.30000000000000004）。 */
export declare function nextVolume(volume: number, delta: number): number;
export type VolumeLevel = "muted" | "low" | "high";
export declare function volumeLevel(volume: number, muted: boolean): VolumeLevel;
/** 倍速的写法：1×、1.25×、0.5×。 */
export declare function formatRate(rate: number): string;
export type MediaErrorKind = "aborted" | "network" | "decode" | "unsupported" | "unknown";
/** HTMLMediaElement.error.code → 种类（MEDIA_ERR_ABORTED 1 … MEDIA_ERR_SRC_NOT_SUPPORTED 4）。 */
export declare function mediaErrorKind(code: number | undefined): MediaErrorKind;
