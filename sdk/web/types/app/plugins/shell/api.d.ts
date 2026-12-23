/** 左内侧边栏的宽度与几种状态（伴随卡片、主画布排版时要知道它占不占位）。 */
export { INNER_SIDEBAR_WIDTH, innerSidebarShownPanel, isInnerSidebarDocked, isInnerSidebarFlyout, isInnerSidebarPinnedShown, } from "./inner-sidebar-frame";
/**
 * 布局计划（服务 shellLayout）：窗口放不下时谁让位、各块实际多宽、主画布动画走完后多宽。
 * 用它的插件在 inject 里写 "shellLayout"。
 */
export { computeShellLayout, SHELL_LAYOUT_SERVICE, type ShellLayoutPlan, STAGE_GAP, STAGE_MIN_WIDTH, stageFits, useShellLayout, useShellLayoutValue, } from "./layout";
/** 能连到的机器（服务 machines）。用它的插件在 inject 里写 "machines"。 */
export { machineNameOf } from "./machine-list";
export { MACHINES_SERVICE, type MachinesService, useMachineConnectPage, useMachines } from "./machines";
export { MachineMenuLabel } from "./machine-menu-label";
export { MachineTabs } from "./machine-tabs";
export type { Machine } from "./extension-points";
/** 全局快捷键（服务 keybindings）。用它的插件在 inject 里写 "keybindings"。 */
export { KEYBINDINGS_SERVICE, type KeybindingsService, useCustomKeys, useKeyLabel } from "./keybindings";
export { keysOf, keysText, matchesKeys } from "./match-keys";
