import * as React from "react";
import * as DialogPrimitive from "@radix-ui/react-dialog";
declare const Dialog: React.FC<DialogPrimitive.DialogProps>;
declare const DialogTrigger: React.ForwardRefExoticComponent<DialogPrimitive.DialogTriggerProps & React.RefAttributes<HTMLButtonElement>>;
declare const DialogPortal: React.FC<DialogPrimitive.DialogPortalProps>;
declare const DialogClose: React.ForwardRefExoticComponent<DialogPrimitive.DialogCloseProps & React.RefAttributes<HTMLButtonElement>>;
declare function DialogOverlay({ className, ...props }: React.ComponentProps<typeof DialogPrimitive.Overlay>): React.JSX.Element;
declare function DialogContent({ className, children, hideClose, onInteractOutside, ...props }: React.ComponentProps<typeof DialogPrimitive.Content> & {
    hideClose?: boolean;
}): React.JSX.Element;
/**
 * 不带任何外观的弹窗内容（自己画整块的全屏层用，比如图片灯箱，L70）：Radix 的焦点圈住、Esc、滚动锁、读屏隔离照旧，
 * 位置、底色、进退场全由调用方给。退场要等的动画写在这个元素自己身上（Radix 等它的 animationend 才卸载）。
 * 不带遮罩：铺满全屏的内容自己就是背板，点空白处关不关由调用方判断。
 */
declare function DialogBareContent({ onInteractOutside, ...props }: React.ComponentProps<typeof DialogPrimitive.Content>): React.JSX.Element;
declare function DialogHeader({ className, ...props }: React.ComponentProps<"div">): React.JSX.Element;
declare function DialogBody({ className, ...props }: React.ComponentProps<"div">): React.JSX.Element;
declare function DialogFooter({ className, ...props }: React.ComponentProps<"div">): React.JSX.Element;
declare function DialogTitle({ className, ...props }: React.ComponentProps<typeof DialogPrimitive.Title>): React.JSX.Element;
declare function DialogDescription({ className, ...props }: React.ComponentProps<typeof DialogPrimitive.Description>): React.JSX.Element;
export { Dialog, DialogPortal, DialogOverlay, DialogTrigger, DialogClose, DialogContent, DialogBareContent, DialogHeader, DialogBody, DialogFooter, DialogTitle, DialogDescription, };
