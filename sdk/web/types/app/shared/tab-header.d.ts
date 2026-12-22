import * as React from "react";
import { type HintSide } from "@vantaloom/plugin-sdk/shared/hint";
/** 顶栏那一条。透传 ref 与属性，可直接作为 ContextMenuTrigger 的子元素。 */
export declare const TabHeader: React.ForwardRefExoticComponent<Omit<React.DetailedHTMLProps<React.HTMLAttributes<HTMLDivElement>, HTMLDivElement>, "ref"> & React.RefAttributes<HTMLDivElement>>;
/** 顶栏最左边的名字：可选的图标 + 一行截断的名字（太长的悬停看全）。 */
export declare function TabHeaderTitle({ icon, title, children, className, }: {
    icon?: React.ReactNode;
    /** 悬停提示（默认就是名字本身，名字不是纯文字时自己给）。 */
    title?: string;
    children: React.ReactNode;
    className?: string;
}): React.JSX.Element;
/** 把后面的东西推到右边。 */
export declare function TabHeaderSpacer(): React.JSX.Element;
/**
 * 顶栏左侧「大字主标题 + 小字全路径/目录副标题」组合容器：
 * 两者加在一起的总宽度严格受限（不超过顶栏 60% 且上限 28rem），各自独立省略号截断并保留悬停全称提示，
 * 确保右侧状态标签与复制/下载/引用等图标按钮始终完整露出。
 */
export declare function TabHeaderLead({ icon, title, titleHint, subtitle, subtitleHint, className, }: {
    icon?: React.ReactNode;
    title: string;
    titleHint?: string;
    subtitle?: string;
    subtitleHint?: string;
    className?: string;
}): React.JSX.Element;
/** 顶栏的图标按钮（28px 见方、16px 图标）。透传 ref，能当菜单 / 弹层的触发器；pressed = 开关按下的样子。 */
export declare const TabHeaderButton: React.ForwardRefExoticComponent<Omit<{
    label: string;
    shortcut?: string;
    hintSide?: HintSide;
    pressed?: boolean;
} & Omit<React.DetailedHTMLProps<React.ButtonHTMLAttributes<HTMLButtonElement>, HTMLButtonElement>, "title" | "aria-label">, "ref"> & React.RefAttributes<HTMLButtonElement>>;
