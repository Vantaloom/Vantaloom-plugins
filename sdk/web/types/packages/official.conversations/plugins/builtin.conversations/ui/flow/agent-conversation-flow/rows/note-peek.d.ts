import * as React from "react";
export declare function NotePeekRow({ rowId, kind, line, children, label, }: {
    /** 事件 id（展开态在容器行表里的键）。 */
    rowId: string;
    /** 挂在 article 上的 data-kind。 */
    kind: string;
    /** 一行缩略的内容（头像、类别、发件人、摘要）。 */
    line: React.ReactNode;
    /** 展开后的全文。 */
    children: React.ReactNode;
    /** 读屏用的说明（「来自 X 的信」）。 */
    label: string;
}): import("react/jsx-runtime").JSX.Element;
