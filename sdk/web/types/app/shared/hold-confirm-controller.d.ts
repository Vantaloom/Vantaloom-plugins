export declare const HOLD_MS = 800;
export interface HoldConfirmControllerOptions {
    holdMs?: number;
    disabled?: boolean;
    now: () => number;
    scheduleFrame: (cb: () => void) => number;
    cancelFrame: (id: number) => void;
    onProgress: (progress: number) => void;
    onConfirm: () => void;
}
export interface HoldConfirmController {
    start: () => void;
    stop: () => void;
    setDisabled: (disabled: boolean) => void;
    isHolding: () => boolean;
}
export declare function isHoldTriggerKey(key: string): boolean;
export declare function shouldStartHoldOnPointerDown(event: {
    button: number;
}, disabled?: boolean): boolean;
/**
 * 用户发言旁小回退按钮的交互分流：
 *   · 不可回退或 0 项 -> "none"
 *   · 恰好 1 项 -> "direct-hold"（直接按住小按钮 0.8s 回退，不弹一层单条目菜单）
 *   · 2 项及以上 -> "menu-hold"（弹出下拉菜单，每项各自按住 0.8s 确认）
 */
export declare function resolveInlineRollbackMode(canRollback: boolean, actionCount: number): "none" | "direct-hold" | "menu-hold";
export declare function createHoldConfirmController(options: HoldConfirmControllerOptions): HoldConfirmController;
