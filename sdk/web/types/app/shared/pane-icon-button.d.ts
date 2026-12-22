import * as React from "react";
import { type HintSide } from "@vantaloom/plugin-sdk/shared/hint";
/**
 * 主画布顶栏 / 标签条上的图标按钮（32px 见方、18px 图标；菜单开着时保持按下的底色）。插件往对话顶栏、
 * 标签条加按钮都用它。透传 props / ref，能直接当 DropdownMenuTrigger 的 asChild。
 */
export declare const PaneIconButton: React.ForwardRefExoticComponent<Omit<{
    label: string;
    shortcut?: string;
    hintSide?: HintSide;
    pressed?: boolean;
} & Omit<React.DetailedHTMLProps<React.ButtonHTMLAttributes<HTMLButtonElement>, HTMLButtonElement>, "title" | "aria-label">, "ref"> & React.RefAttributes<HTMLButtonElement>>;
