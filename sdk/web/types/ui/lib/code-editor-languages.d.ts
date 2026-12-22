import type { Extension } from "@codemirror/state";
export type CodeEditorLanguage = 
/** 纯文本（一行一条的清单、提示词）。 */
"text"
/** Markdown（规则、记忆、技能正文）。 */
 | "markdown" | "json"
/** YAML（Clash 内联配置）。 */
 | "yaml"
/** `KEY=VALUE` / `Key: value` 行（环境变量、请求头）。 */
 | "properties";
/** Tab 缩进（Shift+Tab 反缩进；Esc 再 Tab 离开）的类型；其余类型里 Tab 照常去下一个控件。 */
export declare function languageIndentsWithTab(language: CodeEditorLanguage): boolean;
/** 已经加载好的语言（同步拿，挂新框时不闪一帧没着色的字）；text 是空扩展。 */
export declare function readyCodeEditorLanguage(language: CodeEditorLanguage): Extension | undefined;
/** text 返回 null（不用加载）；加载失败的 Promise 原样留着、不吞——控制台看得见，框照样能编辑。 */
export declare function loadCodeEditorLanguage(language: CodeEditorLanguage): Promise<Extension> | null;
/**
 * 着色：和文件标签页的代码视图、对话里的代码块同一套类名（hl-*，配色是 --hl-*，语法高亮插件的主题会改它们）。
 * 类名到颜色的对应在 styles/components.css 的 .vtl-code-editor 那几条。
 */
export declare const codeEditorHighlighter: import("@lezer/highlight").Highlighter;
