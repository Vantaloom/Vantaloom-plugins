export type ComposerSendKeyMode = "enter" | "mod-enter" | "shift-enter";
/**
 * 这次 Enter 是「发送」还是「换行」。**只认 Enter 键**，别的键一律 false。
 *
 * 三档都显式拒绝 alt——Alt+Enter 在各家里另有含义，绝不能被当成发送吞掉；
 * 同理每一档都排掉了不属于自己的修饰键，免得「Ctrl+Shift+Enter」这种组合在
 * 两档下都成立。IME 组词期（isComposing）由调用方守卫：那一下 Enter 是在选词，
 * 不是在发消息。
 */
export declare function isComposerSubmitKey(mode: ComposerSendKeyMode, event: {
    key: string;
    shiftKey: boolean;
    ctrlKey: boolean;
    metaKey: boolean;
    altKey: boolean;
}): boolean;
/** 发送按钮提示里的键位说明（词典的键）。 */
export declare const COMPOSER_SEND_KEY_HINTS: {
    readonly enter: "sendKey.enter";
    readonly "mod-enter": "sendKey.modEnter";
    readonly "shift-enter": "sendKey.shiftEnter";
};
