import * as React from "react";
import type { DiffTabViewerView } from "./diff/diff-types";
export type DiffView = DiffTabViewerView;
export declare function DiffBlock({ path, diff, view, wrap, className, }: {
    path: string;
    /** 统一 diff（一个整份文件的大块也行，没改的长段会折叠）。 */
    diff: string;
    view?: DiffView;
    wrap?: boolean;
    className?: string;
}): React.JSX.Element;
export declare function DiffStat({ additions, deletions, className }: {
    additions?: number;
    deletions?: number;
    className?: string;
}): React.JSX.Element;
