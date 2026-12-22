/** 路径拆成地址栏的一节一节（Windows 从磁盘开始，其余从 / 开始）。 */
export declare function pathSegments(separator: "\\" | "/", path: string, rootLabel: string): {
    label: string;
    path: string;
}[];
/** 上一级（已经是最顶上给 null）。 */
export declare function parentPath(separator: "\\" | "/", path: string): string | null;
export declare function joinPath(separator: "\\" | "/", dir: string, name: string): string;
/** 路径的最后一节（磁盘根给「本地磁盘 (C:)」）。 */
export declare function baseNameOf(separator: "\\" | "/", path: string, rootLabel: string): string;
export declare function formatSize(size: number | undefined): string;
export declare function formatModified(time: number | undefined): string;
