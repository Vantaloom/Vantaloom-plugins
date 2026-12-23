export interface FileRef {
    /** 路径（去掉了行号后缀；file:// 解码成路径；分隔符照原文）。 */
    path: string;
    line?: number;
    column?: number;
    /** 以分隔符结尾：一个文件夹。 */
    folder?: boolean;
}
/** 正文里认出来的一个引用：[start, end) 是它在这段字里的位置（原文，含行号后缀）。 */
export interface FileRefMatch {
    start: number;
    end: number;
    ref: FileRef;
}
/**
 * 整段是不是一个文件引用：反引号里的内容（code）或 Markdown 链接的目标（link）。
 */
export declare function parseFileRefTarget(raw: string, mode: "code" | "link"): FileRef | null;
/** 一段纯文字（不含 Markdown 记号）里的全部文件引用，按出现顺序。 */
export declare function findFileRefs(text: string): FileRefMatch[];
/** 引用显示用的文件名（最后一节；文件夹也是最后一节）。 */
export declare function fileRefName(ref: FileRef): string;
/**
 * 文件引用在界面上显示什么（12-16 用户定）：只显示文件名，带行号的跟上「:行号」；完整路径在悬停提示里，
 * 右键可以复制。渲染（deliverable-media.tsx）与行高（row-layout）都用它，两边宽度才对得上。
 */
export declare function fileRefDisplay(ref: FileRef): string;
/** Markdown 链接的显示字：作者写的不是路径就照用；写的就是路径（或没写）只显示文件名。 */
export declare function fileRefLinkLabel(label: string, ref: FileRef): string;
/** 绝对路径（Windows 盘符 / UNC / POSIX / ~）：不用再按工作文件夹去找。 */
export declare function isAbsoluteFileRef(ref: FileRef): boolean;
