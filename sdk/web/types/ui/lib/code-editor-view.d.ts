import { EditorView } from "@codemirror/view";
import { type CodeEditorLanguage } from "@vantaloom/ui/lib/code-editor-languages";
export interface CodeEditorOptions {
    value: string;
    language: CodeEditorLanguage;
    placeholder: string;
    readOnly: boolean;
    disabled: boolean;
    ariaLabel: string | undefined;
    invalid: boolean;
    minRows: number;
    maxRows: number;
    rows: number;
}
export interface CodeEditorCallbacks {
    onChange(text: string): void;
    onBlur(text: string): void;
    /** Ctrl/⌘+Enter：调用方没给时返回 false，让默认按键接着处理。 */
    onSubmit(): boolean;
    onRows(rows: number): void;
    onSyntaxInvalid(invalid: boolean): void;
}
export declare class CodeEditorController {
    readonly view: EditorView;
    private readonly languageSlot;
    private readonly behaviourSlot;
    private readonly editableSlot;
    private readonly attributesSlot;
    private readonly placeholderSlot;
    private language;
    private lastValue;
    private rows;
    private minRows;
    private maxRows;
    /** 聚焦期间（以及「按下鼠标导致的失焦」到松开为止）高度只长不缩。 */
    private held;
    private pointerDown;
    private releaseOnPointerUp;
    private settleTimer;
    private syntaxInvalid;
    private destroyed;
    private readonly callbacks;
    constructor(parent: HTMLElement, options: CodeEditorOptions, callbacks: CodeEditorCallbacks);
    destroy(): void;
    /** 聚焦；at 给了就把光标放到开头 / 末尾（例如引用回复后接着往下写）。 */
    focus(at?: "start" | "end"): void;
    blur(): void;
    /** 受控值：和自己最后发出 / 收到的一样就不动；不一样只替换真正变了的那一段（光标留在原处）。 */
    setValue(value: string): void;
    setLanguage(language: CodeEditorLanguage): void;
    setEditable(readOnly: boolean, disabled: boolean): void;
    setAttributes(ariaLabel: string | undefined, invalid: boolean, disabled: boolean): void;
    setPlaceholder(text: string): void;
    setRowBounds(minRows: number, maxRows: number): void;
    private behaviourFor;
    private editableFor;
    private attributesFor;
    private ensureLanguage;
    private onUpdate;
    private onFocusChanged;
    private readonly onPointerDown;
    private readonly onPointerUp;
    private attachPointerWatch;
    private detachPointerWatch;
    private releaseHold;
    private measureRows;
    /** json：合法（或空）立刻消；不合法时，聚焦中停手一会儿再标，失焦 / 外部改写 / 刚挂上立刻标。 */
    private checkSyntax;
    private showSyntaxError;
}
