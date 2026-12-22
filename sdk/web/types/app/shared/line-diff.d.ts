export type LineDiffType = "context" | "insert" | "delete";
export interface LineDiffLine {
    type: LineDiffType;
    content: string;
    /** 改动前的行号（insert 没有）。 */
    oldLineNumber?: number;
    /** 改动后的行号（delete 没有）。 */
    newLineNumber?: number;
}
export interface LineDiffOptions {
    /** 比较时不看空白（和 git diff -w 一样：只差在空格 / 缩进的两行算同一行）。 */
    ignoreWhitespace?: boolean;
}
/** 两段文字逐行比较。 */
export declare function diffLines(before: string, after: string, options?: LineDiffOptions): LineDiffLine[];
export declare function lineDiffStats(lines: readonly LineDiffLine[]): {
    additions: number;
    deletions: number;
};
/**
 * 逐行结果 → 统一 diff 文本（和 git diff 一样的形状）。默认整份文件放进一个块（不变的行也在），
 * 查看器自己把长段不变的折起来、还能一段段展开；没有改动给 ""。
 */
export declare function toUnifiedDiff(lines: readonly LineDiffLine[]): string;
