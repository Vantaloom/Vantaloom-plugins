import type * as React from "react";
export declare const SIDEBAR_SEAMS: {
    /** 面板顶部标题行。props: PanelHeaderProps */
    readonly panelHeader: "sidebar.panel.header";
    /** 内侧栏底部账号栏。 */
    readonly accountFooter: "sidebar.account.footer";
};
export declare const SIDEBAR_SLOTS: {
    /** 账号栏下拉菜单（主题项之前）。context: void，内容用 DropdownMenuItem */
    readonly accountMenu: "sidebar.account.menu";
};
export interface PanelHeaderProps {
    title: string;
    /** 紧跟在标题后面的小件（会话面板的收件箱按钮）。 */
    titleTrailing?: React.ReactNode;
    children?: React.ReactNode;
}
