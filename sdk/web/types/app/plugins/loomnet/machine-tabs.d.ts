import * as React from "react";
import type { LoomMachine } from "./api";
export declare function machineIcon(machine: Pick<LoomMachine, "os">): React.ComponentType<{
    className?: string;
}>;
export declare function MachineTabs({ machines, activeId, onSelect, label, }: {
    machines: readonly LoomMachine[];
    activeId: string;
    onSelect: (id: string) => void;
    /** 整条标签的读屏名字。 */
    label: string;
}): React.JSX.Element;
