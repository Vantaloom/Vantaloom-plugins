export declare const CONTEXT_CHIP_CLASS = "flex h-6 max-w-56 items-center gap-1.5 rounded-lg border border-border bg-background px-2 text-body text-foreground/85 shadow-xs transition-colors hover:bg-muted/50 data-[state=open]:bg-muted/50 [&>svg]:size-3.5 [&>svg]:shrink-0 [&>svg]:stroke-[1.75] [&>svg]:text-muted-foreground";
export declare const CONTEXT_ICON_BUTTON_CLASS = "flex size-6 items-center justify-center rounded-lg border border-border bg-background text-muted-foreground shadow-xs transition-colors hover:bg-muted/50 [&>svg]:size-3.5 [&>svg]:shrink-0 [&>svg]:stroke-[1.75]";
export declare const CONTEXT_MENU_CONTENT_CLASS = "min-w-52 rounded-2xl border border-border bg-popover p-1 shadow-float";
export declare const CONTEXT_MENU_ITEM_CLASS = "h-[26px] min-h-0 gap-2 rounded-md px-2.5 py-0 text-body font-normal";
export declare const CONTEXT_SECTION_LABEL_CLASS = "px-2.5 pb-0.5 pt-1 text-label text-muted-foreground/70";
export type ResolvedHost = {
    id: string;
    name: string;
    isLocal: boolean;
    online?: boolean;
};
export type MachineOption = {
    id: string;
    name: string;
    isLocal: boolean;
    online: boolean;
    reachable: boolean;
};
/**
 * 「计划」chip —— 开合输入框上方的计划/任务停靠面板。
 */
export declare function PlanTasksChip({ open, onToggle, }: {
    open?: boolean;
    onToggle: () => void;
}): import("react").JSX.Element;
