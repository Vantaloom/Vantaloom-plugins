/** 左内侧边栏的宽度与几种状态（伴随卡片、主画布排版时要知道它占不占位）。 */
export { INNER_SIDEBAR_WIDTH, innerSidebarShownPanel, isInnerSidebarDocked, isInnerSidebarFlyout, isInnerSidebarPinnedShown, } from "./inner-sidebar-frame";
/**
 * 布局计划（服务 shellLayout）：窗口放不下时谁让位、各块实际多宽、主画布动画走完后多宽。
 * 用它的插件在 inject 里写 "shellLayout"。
 */
export { computeShellLayout, SHELL_LAYOUT_SERVICE, type ShellLayoutPlan, STAGE_GAP, STAGE_MIN_WIDTH, stageFits, useShellLayout, useShellLayoutValue, } from "./layout";
/** 按键写法（"Mod+K"、"Ctrl/⌘+K"、"Alt+Shift+\\"）对上这次按键没有。规则见 KEYBINDINGS 的说明。 */
export declare function matchesKeys(event: KeyboardEvent, keys: string | readonly string[]): boolean;
