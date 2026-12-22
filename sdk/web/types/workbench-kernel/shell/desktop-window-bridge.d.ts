/** 伴随卡片的默认宽度：手机宽（2026-12-01 用户定）。 */
export declare const COMPANION_DEFAULT_WIDTH = 390;
/** 伴随卡片最窄多宽（拖缝的下限；停靠需要的最少空间）。 */
export declare const COMPANION_MIN_WIDTH = 320;
export type ShellCtl = {
    port: number;
    token: string;
};
/**
 * 开局的深浅色：读 <html> 上已有的 class（工作台 <head> 里的首屏脚本在第一帧之前按上次的设置设好，L74）。
 * 内核不自己定主题、也不存：主题的真源是后端设置，由 core.settings 回填。
 */
export declare function readDocumentTheme(): "dark" | "light";
export declare function readWailsShellCtl(): {
    isShell: boolean;
    ctl: ShellCtl | null;
};
export declare function syncDocumentThemeClass(theme: "dark" | "light"): void;
/**
 * Dispatches native Wails shell window control actions if running inside the desktop shell.
 * Returns `true` when handled natively by the desktop bridge, `false` when running in browser preview mode.
 */
export declare function dispatchNativeWindowAction(op: "minimise" | "toggle-maximise" | "close" | "drag", onNativeFailure?: (err: unknown) => void): boolean;
