export type KeyHintSegment = {
    text: string;
} | {
    combo: string;
};
/**
 * 「Ctrl/⌘」→ 按平台取一个。只收「一个 Mac 写法 + 一个非 Mac 写法」的二选一；
 * 三项以上（「Ctrl/Alt/⌘」）或没有 Mac 写法的（「↑/↓」）原样保留——收成一个
 * 会悄悄丢掉其中的键。
 */
export declare function resolveKeyAlternatives(key: string, mac: boolean): string;
/** 把一个组合拆成逐个键帽的文字；拆不干净返回 null（由调用方整串成一个键帽）。 */
export declare function splitKeyCombo(combo: string): string[] | null;
/** 一段说明文字切成「普通文字」与「按键组合」交替的片段。 */
export declare function segmentKeyHint(text: string): KeyHintSegment[];
/**
 * 这段文字是不是「纯按键说明」——除了认出的按键，只剩空白与「/ 或 、 · ，」
 * 这类分隔。悬停说明的括号后缀、菜单快捷键列据此决定要不要换成键帽。
 */
export declare function isKeyHint(text: string): boolean;
/**
 * 菜单快捷键列的字符串怎么画：整串只由 ASCII/按键符号组成（「F」「Ctrl D」
 * 「⌫」）⇒ 整串就是一个组合；含中文的纯按键说明 ⇒ 逐段换键帽；其余（例如
 * 「当前」）⇒ 原文。
 */
export declare function shortcutLabelKind(text: string): "combo" | "hint" | "text";
/** 悬停说明「标签（Ctrl+S）」→ { label, keys }；括号里不是纯按键说明则 null。 */
export declare function splitTooltipShortcut(text: string): {
    label: string;
    keys: string;
} | null;
