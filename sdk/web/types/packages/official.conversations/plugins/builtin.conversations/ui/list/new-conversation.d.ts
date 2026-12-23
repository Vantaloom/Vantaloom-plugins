import * as React from "react";
import { DropdownMenuItem, DropdownMenuSeparator, DropdownMenuSub, DropdownMenuSubContent, DropdownMenuSubTrigger } from "@vantaloom/ui/components/dropdown-menu";
import { type Context } from "@vantaloom/workbench-kernel";
import { type AgentRuntimeItemsProps, type NewConversationMenuProps, type NewConversationTarget } from "../modules/conversation-list/extension-points";
export interface NewConversationMenuPrimitives {
    Item: React.ComponentType<React.ComponentProps<typeof DropdownMenuItem>>;
    Separator: React.ComponentType<React.ComponentProps<typeof DropdownMenuSeparator>>;
    Sub: React.ComponentType<React.ComponentProps<typeof DropdownMenuSub>>;
    SubTrigger: React.ComponentType<React.ComponentProps<typeof DropdownMenuSubTrigger>>;
    SubContent: React.ComponentType<React.ComponentProps<typeof DropdownMenuSubContent>>;
}
export declare function useNewConversationMenuPrimitives(): NewConversationMenuPrimitives;
/** 按选定的智能体目标创建并打开新对话（顶栏「+」与空白处右键菜单共用，杜绝无智能体裸建）。 */
export declare function pickAndOpenNewConversation(ctx: Context, target: NewConversationTarget): void;
/** 缝 newConversationMenu 的默认实现：能连别的机器时先选机器（离线的灰着），二级菜单是它的运行时；否则直接列本机的。 */
export declare function DefaultNewConversationMenu({ pick, runtimeItemMenu }: NewConversationMenuProps): import("react/jsx-runtime").JSX.Element | import("react/jsx-runtime").JSX.Element[];
/** 缝 agentRuntimeItems 的默认实现：默认不预设任何开箱智能体（当 builtin.acp 停用时提示先启用并自建）。 */
export declare function DefaultAgentRuntimeItems(_props: AgentRuntimeItemsProps): import("react/jsx-runtime").JSX.Element;
/** 右键菜单内的「新建对话 ▸ 智能体列表」二级子菜单（使用 ContextMenu 原语，避免 Radix DropdownMenu Context 冲突）。 */
export declare function NewConversationContextSubMenu({ icon, label, onPick, }: {
    icon?: React.ReactNode;
    label: string;
    onPick: (target: NewConversationTarget) => void;
}): import("react/jsx-runtime").JSX.Element;
/**
 * 标题行的加号（或别的图标）：点开新建菜单，选定了调 onPick（菜单收起，从智能体项的右键菜单里选的也一样）。
 * runtimeItemMenu：智能体项带右键菜单（插槽 agentRuntimeItemMenu），只有「新建对话」给。
 * trigger：标题行的图标按钮（默认），或行尾悬停才出现的小按钮（工程名右边的「+」）。
 * machine：只列这台机器的智能体（工程模板定了所在机器时）；不给 = 同「新建对话」（缝 newConversationMenu）。
 */
export declare function NewConversationButton({ label, children, onPick, runtimeItemMenu, trigger, machine, onOpenChange, }: {
    label: string;
    children: React.ReactNode;
    onPick: (target: NewConversationTarget) => void;
    runtimeItemMenu?: boolean;
    trigger?: "header" | "row";
    machine?: AgentRuntimeItemsProps["machine"];
    /** 菜单开合（浮出的内侧栏里开着菜单时要挽留浮层）。 */
    onOpenChange?: (open: boolean) => void;
}): import("react/jsx-runtime").JSX.Element;
