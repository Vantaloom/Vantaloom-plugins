import * as React from "react";
import { type TerminalSession } from "@vantaloom/plugin-sdk/plugins/terminal-sessions/api";
export interface TerminalPaneProps {
    session: TerminalSession;
    /** 这一栏是当前的（键盘焦点、光标闪）。 */
    active: boolean;
    /** 关闭（标签页：关掉这张标签；终端页：结束这个终端）。 */
    onClose: () => void;
    /** 再开一个同样的（同目录、同命令）。 */
    onDuplicate: () => void;
    /** 「看这个终端改了什么」（有「改动」标签时才给）。 */
    onReviewChanges?: () => void;
    /** 标题条「…」前面多放的按钮（终端页的分屏）。 */
    headerExtra?: React.ReactNode;
    /** 超窄分屏下当 headerExtra 也被收进「…」菜单时的替代菜单项。 */
    headerExtraOverflowMenu?: React.ReactNode;
    /** 「…」菜单末尾多放的项（终端页的分屏挪动）。 */
    menuExtra?: React.ReactNode;
    /** 指针在这一栏里按下（分屏时据此换当前栏）。 */
    onFocus?: () => void;
    className?: string;
}
export declare function TerminalPane({ session, active, onClose, onDuplicate, onReviewChanges, headerExtra, headerExtraOverflowMenu, menuExtra, onFocus, className, }: TerminalPaneProps): React.JSX.Element;
