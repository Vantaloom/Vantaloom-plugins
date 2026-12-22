/** `.cm-content` 的上下内边距（px），组件的主题与这里的高度公式共用。 */
export declare const CODE_EDITOR_PAD_Y_PX = 6;
/** 外框描边（px，上下各一道），高度按 border-box 算。 */
export declare const CODE_EDITOR_BORDER_PX = 1;
export interface CodeEditorRowsInput {
    /** 显示出来的行数（折行后）；算不出来时给 null，按最少行数。 */
    visualLines: number | null;
    minRows: number;
    maxRows: number;
    /** 聚焦期间的当前行数：结果不低于它（只长不缩）；不聚焦时给 null。 */
    heldRows: number | null;
}
/** 最少 / 最多规范成正整数，最多不小于最少。 */
export declare function normalizeRowBounds(minRows: number, maxRows: number): {
    min: number;
    max: number;
};
export declare function codeEditorRows({ visualLines, minRows, maxRows, heldRows }: CodeEditorRowsInput): number;
/** 逻辑行数（换行符数 + 1）：挂上编辑器之前的首帧占位用。`\r\n` / `\r` 与 CodeMirror 一样各算一个换行。 */
export declare function logicalLineCount(text: string): number;
/**
 * 由 CodeMirror 量到的尺寸算显示行数：(内容高度 − 上下内边距) ÷ 默认行高。
 * 行高还没量到（≤ 0，比如挂在 display:none 的容器里）时返回 null，调用方保持原高度。
 */
export declare function visualLineCount({ contentHeight, paddingTop, paddingBottom, lineHeight, }: {
    contentHeight: number;
    paddingTop: number;
    paddingBottom: number;
    lineHeight: number;
}): number | null;
/** 外框高度（CSS）：行数 × 代码行高令牌 + 上下内边距 + 上下描边。行高随界面缩放，所以不写死像素。 */
export declare function codeEditorHeight(rows: number): string;
