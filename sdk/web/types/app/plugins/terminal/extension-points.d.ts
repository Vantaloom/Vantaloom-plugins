import type { SplitSide } from "@vantaloom/plugin-sdk/shared/workbench-drag";
export declare const TERMINAL_HOST_DROP_ATTR = "data-vtl-drop-terminal-host";
export declare const TERMINAL_PANE_DROP_ATTR = "data-vtl-drop-terminal-pane";
export declare const TERMINAL_SPLIT_DROP_TARGET_ID = "terminal-split";
export declare const TERMINAL_EVENTS: {
    readonly splitInto: "terminal/split-into";
};
export interface TerminalSplitIntoEvent {
    hostId: string;
    paneSessionId: string;
    addedSessionIds: readonly string[];
    side: SplitSide;
}
declare module "cordis" {
    interface Events {
        "terminal/split-into"(event: TerminalSplitIntoEvent): void;
    }
}
declare module "@/plugins/drag-drop/extension-points" {
    interface WorkbenchDragPayload {
        /** 若提供（非空），允许拖入已打开的终端窗格按方位创建分屏。 */
        terminalSplitSessionIds?: readonly string[];
    }
}
