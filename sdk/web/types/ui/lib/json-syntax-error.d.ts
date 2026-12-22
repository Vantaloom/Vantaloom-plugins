/** 合法（或只有空白）返回 null；否则返回第一处错误的偏移（文本意外结束时 = 文本长度）。空白算「没填」，不算错。 */
export declare function jsonSyntaxErrorAt(text: string): number | null;
/**
 * 出错位置要标出来的那一段：出错的那个字符（代理对算一个字）；出错处是行尾 / 文本末尾（意外结束）时，
 * 往回找最近一个非空白字符。整段都是空白时返回 null。
 */
export declare function errorMarkRange(text: string, offset: number): {
    from: number;
    to: number;
} | null;
