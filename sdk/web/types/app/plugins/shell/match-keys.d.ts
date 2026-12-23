/** 按键写法（"Mod+K"、"Ctrl/⌘+K"、"Alt+Shift+\\"）对上这次按键没有。规则见 KEYBINDINGS 的说明。 */
export declare function matchesKeys(event: KeyboardEvent, keys: string | readonly string[]): boolean;
/** 这次按键的写法，matchesKeys 一定认得；只按了修饰键，或者认不出键位时是 null。 */
export declare function keysOf(event: KeyboardEvent): string | null;
/** 按键写法在界面上怎么显示。 */
export declare const keysText: (keys: string) => string;
