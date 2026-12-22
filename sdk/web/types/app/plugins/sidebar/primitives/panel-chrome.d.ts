import * as React from "react";
import { type LucideIcon } from "lucide-react";
import { type HintSide } from "@vantaloom/plugin-sdk/shared/hint";
import { type PanelHeaderProps } from "../extension-points";
/** 给菜单的 onOpenChange 用：开着时挽留浮出的内侧栏，关上（或卸载）时放手。 */
export declare function useFlyoutRetain(): (open: boolean) => void;
/**
 * 高度展开 / 收起：grid-template-rows 过渡，任何时刻反向都从当前高度接着走。
 * 收起的过渡走完就不再渲染里面的东西（一开始就收着的从不渲染）。
 */
export declare function CollapsibleRegion({ open, className, children, }: {
    open: boolean;
    className?: string;
    children: React.ReactNode;
}): React.JSX.Element;
/** 面板顶部的一行：标题 + 右侧小图标按钮。占一行，不做大标题。 */
export declare function PanelHeader({ title, titleTrailing, children }: PanelHeaderProps): React.JSX.Element;
/** 面板里用这个：经 sidebar.panel.header 缝渲染，插件能包装 / 替换标题行。 */
export declare function PanelHeaderSeam(props: PanelHeaderProps): React.JSX.Element;
/** 标题行右侧的图标按钮。透传其余 props / ref，可以直接当 DropdownMenuTrigger 的 asChild。 */
export declare function HeaderIconButton({ label, shortcut, hintSide, pressed, className, children, ...props }: {
    label: string;
    shortcut?: string;
    hintSide?: HintSide;
    pressed?: boolean;
} & Omit<React.ComponentProps<"button">, "aria-label" | "title">): React.JSX.Element;
/** 行右侧、鼠标悬停才出现的小按钮（工程行的「新建智能体 / 新建对话」等）。显隐由所在行控制。 */
export declare function RowHoverButton({ label, shortcut, className, children, ...props }: {
    label: string;
    shortcut?: string;
} & Omit<React.ComponentProps<"button">, "aria-label" | "title">): React.JSX.Element;
/** 列表顶部的动作行（新建对话 / 新建工程 …）。 */
export declare function ActionRow({ icon: Icon, label, onClick, }: {
    icon: LucideIcon;
    label: string;
    onClick: () => void;
}): React.JSX.Element;
/**
 * 通用列表行（左轨上别的面板用）：左边状态点或小图标、标题、行尾一小段灰字。
 * 与会话行同一套密度（px-3 py-1 / text-body / rounded-lg）。
 */
export declare function ListRow({ leading, title, meta, active, emphasized, muted, onSelect, }: {
    leading?: React.ReactNode;
    title: string;
    meta?: React.ReactNode;
    active?: boolean;
    emphasized?: boolean;
    muted?: boolean;
    onSelect: () => void;
}): React.JSX.Element;
/** 列表行左边的状态点（颜色即状态）。 */
export declare function StateDot({ tone, }: {
    tone: "info" | "success" | "warning" | "danger" | "idle";
}): React.JSX.Element;
/** 分组头：灰色小字（12px）+ 前置图标 + 计数 + 折叠箭头，右侧可放这一组的操作。 */
export declare function SectionHeader({ icon, label, count, open, onToggle, children, }: {
    icon?: React.ReactNode;
    label: string;
    count?: number;
    open?: boolean;
    onToggle?: () => void;
    children?: React.ReactNode;
}): React.JSX.Element;
/** 一个可折叠的分组：分组头 + 内容。组与组之间留得比行与行之间宽。 */
export declare function Section({ icon, label, count, actions, defaultOpen, className, children, }: {
    icon?: React.ReactNode;
    label: string;
    count?: number;
    actions?: React.ReactNode;
    defaultOpen?: boolean;
    className?: string;
    children: React.ReactNode;
}): React.JSX.Element;
/** 子级缩进：左侧一道细引导线（分支 / 同伴 / 文件夹成员 / 工程里的会话）。 */
export declare function GuideIndent({ children }: {
    children: React.ReactNode;
}): React.JSX.Element;
