import * as React from "react";
declare function Kbd({ className, ...props }: React.ComponentProps<"kbd">): React.JSX.Element;
declare function KbdGroup({ className, ...props }: React.ComponentProps<"kbd">): React.JSX.Element;
/** 一个组合 → 一组键帽。`keys` 可以是「Ctrl+Shift+Z」「Ctrl 0」「⇧F」或已拆好的数组。 */
declare function KbdCombo({ keys, className, ...props }: Omit<React.ComponentProps<"kbd">, "children"> & {
    keys: string | readonly string[];
}): React.JSX.Element;
/** 一段说明文字里，把认得出的按键（组合）换成键帽，其余原样。 */
declare function KbdText({ text, className, ...props }: Omit<React.ComponentProps<"span">, "children"> & {
    text: string;
}): React.JSX.Element;
/** 菜单快捷键列的内容（见 lib/key-hint 的 shortcutLabelKind）。 */
declare function renderShortcutLabel(children: React.ReactNode): React.ReactNode;
export { Kbd, KbdGroup, KbdCombo, KbdText, renderShortcutLabel };
