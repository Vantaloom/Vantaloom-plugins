import * as React from "react";
type ItemProps = {
    className?: string;
    disabled?: boolean;
    onSelect?: (event: Event) => void;
    onPointerDown?: React.PointerEventHandler<HTMLDivElement>;
    onPointerUp?: React.PointerEventHandler<HTMLDivElement>;
    onPointerLeave?: React.PointerEventHandler<HTMLDivElement>;
    onPointerCancel?: React.PointerEventHandler<HTMLDivElement>;
    onBlur?: React.FocusEventHandler<HTMLDivElement>;
    onKeyDown?: React.KeyboardEventHandler<HTMLDivElement>;
    onKeyUp?: React.KeyboardEventHandler<HTMLDivElement>;
    children?: React.ReactNode;
};
export declare function HoldConfirmItem({ item: Item, icon: Icon, label, status, disabled, onConfirm, }: {
    /** DropdownMenuItem 或 ContextMenuItem。 */
    item: React.ComponentType<ItemProps>;
    icon: React.ComponentType<{
        className?: string;
    }>;
    label: string;
    /** 右边的短状态（「按住」，或不能用时的原因）。 */
    status: string;
    disabled?: boolean;
    onConfirm: () => void;
}): React.JSX.Element;
export {};
