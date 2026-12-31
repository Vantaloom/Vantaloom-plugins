import * as React from "react";
import { type ContextMenuTarget } from "@vantaloom/ui/components/context-menu";
type QuoteHandler = (selectedText: string) => void;
/** 登记一块区域支持「选中文字右键 → 加到对话」（例如对话流、拉取请求文档）。 */
export declare function useSelectionQuoteTarget(ref: React.RefObject<HTMLElement | null>, onQuote?: QuoteHandler): void;
/**
 * 放在局部 <ContextMenuContent> 最顶部：当右键时存在非空文字选区，第一项给出「复制」，
 * 若提供 onAddToChat（或选区在已登记区域内），第二项给出「加到对话」。
 */
export declare function SelectionContextItems({ onAddToChat, }: {
    onAddToChat?: (selectedText: string) => void;
}): React.JSX.Element | null;
/** 同一个下拉菜单支持左、右键打开时，只在右键路径追加全局操作。 */
export declare function useContextDropdown(target: ContextMenuTarget, onChange?: (open: boolean) => void): {
    open: boolean;
    onOpenChange(open: boolean): void;
    onContextMenu(event: React.MouseEvent): void;
    extensions: React.JSX.Element | null;
};
/** 挂在外框根部：全工作台（含 Portal 弹窗）右键兜底宿主。 */
export declare function GlobalContextMenuHost(): React.ReactPortal | null;
export {};
