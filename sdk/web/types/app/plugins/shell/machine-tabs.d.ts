import * as React from "react";
import type { Machine } from "./extension-points";
export declare function MachineTabs({ machines, activeId, onSelect, label, }: {
    machines: readonly Machine[];
    activeId: string;
    onSelect: (id: string) => void;
    /** 整条标签的读屏名字。 */
    label: string;
}): React.JSX.Element;
