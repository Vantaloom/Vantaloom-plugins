import * as React from "react";
export declare const TAB_MAX_WIDTH = 138;
export declare const TAB_MIN_WIDTH = 96;
export interface TabStripProps extends React.ComponentProps<"div"> {
    /** 拖动排序中：滑块藏起来（底色画在被拖的标签自己身上）、竖线全隐。 */
    dragging?: boolean;
}
export declare const TabStrip: React.ForwardRefExoticComponent<Omit<TabStripProps, "ref"> & React.RefAttributes<HTMLDivElement>>;
export interface TabStripItemProps extends React.ComponentProps<"div"> {
    icon?: React.ReactNode;
    /** 标签上的名字。 */
    label: React.ReactNode;
    active: boolean;
    /** 名字后面那一格（关闭钮…）。 */
    trailing?: React.ReactNode;
    /** 点不了（离线的机器…）：灰着。 */
    disabled?: boolean;
    /** 拖动中：底色画在自己身上（滑块藏起来了）。 */
    held?: boolean;
}
export declare const TabStripItem: React.ForwardRefExoticComponent<Omit<TabStripItemProps, "ref"> & React.RefAttributes<HTMLDivElement>>;
/** 相邻两个标签之间的竖线。 */
export declare function TabStripDivider(): React.JSX.Element;
