import * as React from "react";
import { type ShellSnapshot } from "@vantaloom/workbench-kernel";
import { INNER_SIDEBAR_WIDTH } from "./layout";
export { INNER_SIDEBAR_WIDTH };
/** 左内侧边栏固定展开着、放得下（占位、推开主画布）。 */
export declare function isInnerSidebarDocked(shell: ShellSnapshot): boolean;
/** 左内侧边栏按「悬停浮出」工作（没固定，或固定了但放不下）。 */
export declare function isInnerSidebarFlyout(shell: ShellSnapshot): boolean;
/** 左内侧边栏此刻打开着、正显示哪块面板（左轨按钮 id）；收着时为 null。 */
export declare function innerSidebarShownPanel(shell: ShellSnapshot): string | null;
/** 「固定展开」这个按钮现在该显示成按下：固定着，且停靠着或正浮出着（放不下时看得见才算）。 */
export declare function isInnerSidebarPinnedShown(shell: ShellSnapshot): boolean;
export declare function WorkbenchInnerSidebar(): React.JSX.Element | null;
