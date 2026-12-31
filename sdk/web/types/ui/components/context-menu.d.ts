import * as React from "react";
import * as ContextMenuPrimitive from "@radix-ui/react-context-menu";
/** 只传调用方主动公开的业务定位信息，不向插件暴露触发元素和原始事件。 */
export interface ContextMenuTarget {
    kind: string;
    id?: string;
    scope?: string;
}
export interface ContextMenuExtensionProps {
    target: ContextMenuTarget;
    menuKind: "context" | "dropdown" | "fallback";
    Item: React.ComponentType<{
        children: React.ReactNode;
        disabled?: boolean;
        onSelect: () => void;
    }>;
    Separator: React.ComponentType;
}
export declare const ContextMenuExtensionProvider: React.Provider<React.ComponentType<ContextMenuExtensionProps> | null>;
export declare function ContextMenuExtensions(props: ContextMenuExtensionProps): React.JSX.Element | null;
declare function ContextMenu({ onOpenChange, ...props }: React.ComponentProps<typeof ContextMenuPrimitive.Root>): React.JSX.Element;
declare function ContextMenuTrigger(props: React.ComponentProps<typeof ContextMenuPrimitive.Trigger>): React.JSX.Element;
declare function ContextMenuGroup(props: React.ComponentProps<typeof ContextMenuPrimitive.Group>): React.JSX.Element;
declare function ContextMenuPortal(props: React.ComponentProps<typeof ContextMenuPrimitive.Portal>): React.JSX.Element;
declare function ContextMenuSub(props: React.ComponentProps<typeof ContextMenuPrimitive.Sub>): React.JSX.Element;
declare function ContextMenuContent({ className, children, menuTarget, ...props }: React.ComponentProps<typeof ContextMenuPrimitive.Content> & {
    menuTarget?: ContextMenuTarget;
}): React.JSX.Element;
declare function ContextMenuItem({ className, inset, variant, ...props }: React.ComponentProps<typeof ContextMenuPrimitive.Item> & {
    inset?: boolean;
    variant?: "default" | "destructive";
}): React.JSX.Element;
declare function ContextMenuLabel({ className, inset, ...props }: React.ComponentProps<typeof ContextMenuPrimitive.Label> & {
    inset?: boolean;
}): React.JSX.Element;
declare function ContextMenuSeparator({ className, ...props }: React.ComponentProps<typeof ContextMenuPrimitive.Separator>): React.JSX.Element;
declare function ContextMenuShortcut({ className, children, ...props }: React.ComponentProps<"span">): React.JSX.Element;
declare function ContextMenuSubTrigger({ className, inset, children, ...props }: React.ComponentProps<typeof ContextMenuPrimitive.SubTrigger> & {
    inset?: boolean;
}): React.JSX.Element;
declare function ContextMenuSubContent({ className, ...props }: React.ComponentProps<typeof ContextMenuPrimitive.SubContent>): React.JSX.Element;
export { ContextMenu, ContextMenuTrigger, ContextMenuContent, ContextMenuItem, ContextMenuLabel, ContextMenuSeparator, ContextMenuShortcut, ContextMenuGroup, ContextMenuPortal, ContextMenuSub, ContextMenuSubContent, ContextMenuSubTrigger, };
