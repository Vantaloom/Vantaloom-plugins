import * as React from "react";
import { type CodeEditorLanguage } from "@vantaloom/ui/lib/code-editor-languages";
export type { CodeEditorLanguage };
export interface CodeEditorProps {
    value: string;
    onChange?: (value: string) => void;
    /** 这个框里装的是什么（插件声明）；缺省 text。 */
    language?: CodeEditorLanguage;
    /** 最少几行（空框的高度）；缺省 3。 */
    minRows?: number;
    /** 最多几行，再多在框里滚；缺省 12。 */
    maxRows?: number;
    placeholder?: string;
    /** 能选、能复制，不能改；外观不变淡。 */
    readOnly?: boolean;
    /** 变淡、点不进去。 */
    disabled?: boolean;
    /** 调用方自己判出来的错（json 的语法错框自己会判）。 */
    invalid?: boolean;
    /** 焦点离开时，带着当时的全文。 */
    onBlur?: (value: string) => void;
    /** Ctrl/⌘+Enter。 */
    onSubmit?: () => void;
    className?: string;
    "aria-label"?: string;
    /** 挂上就聚焦，光标在末尾。 */
    autoFocus?: boolean;
    ref?: React.Ref<CodeEditorHandle>;
}
/** 外面要主动聚焦 / 失焦时用（例如引用回复后把光标放到末尾）。 */
export interface CodeEditorHandle {
    focus(at?: "start" | "end"): void;
    blur(): void;
}
declare function CodeEditor({ value, onChange, language, minRows, maxRows, placeholder, readOnly, disabled, invalid, onBlur, onSubmit, className, "aria-label": ariaLabel, autoFocus, ref, }: CodeEditorProps): React.JSX.Element;
export { CodeEditor };
