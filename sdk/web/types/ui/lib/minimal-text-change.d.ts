export interface TextChange {
    from: number;
    to: number;
    insert: string;
}
/** 相同返回 null；否则返回「把 prev 的 [from, to) 换成 insert」= next。公共前后缀不重叠，也不切开代理对。 */
export declare function minimalTextChange(prev: string, next: string): TextChange | null;
