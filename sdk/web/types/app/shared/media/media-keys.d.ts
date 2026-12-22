export interface KeyLike {
    key: string;
    ctrlKey?: boolean;
    metaKey?: boolean;
    altKey?: boolean;
    shiftKey?: boolean;
}
export type ImageKeyAction = {
    type: "zoom-in";
} | {
    type: "zoom-out";
} | {
    type: "fit";
} | {
    type: "actual";
} | {
    type: "rotate";
} | {
    type: "pan";
    dx: number;
    dy: number;
};
export declare function imageKeyAction(event: KeyLike): ImageKeyAction | null;
/** 后退 / 前进一次几秒、音量一次调多少。 */
export declare const SEEK_STEP_SECONDS = 5;
export declare const VOLUME_STEP = 0.1;
export type VideoKeyAction = {
    type: "toggle-play";
} | {
    type: "seek-by";
    seconds: number;
} | {
    type: "seek-to";
    at: "start" | "end";
} | {
    type: "volume-by";
    delta: number;
} | {
    type: "toggle-mute";
} | {
    type: "toggle-fullscreen";
};
export declare function videoKeyAction(event: KeyLike): VideoKeyAction | null;
/**
 * 按键是不是该留给焦点所在的控件自己：按钮上的空格 / 回车会点它（再由播放器切一次就切了两次）；
 * 滑块自己处理方向键。target 只看这几个属性，单测不用 DOM。
 */
export declare function keyBelongsToControl(key: string, target: {
    tagName?: string;
    role?: string | null;
    isContentEditable?: boolean;
} | null): boolean;
