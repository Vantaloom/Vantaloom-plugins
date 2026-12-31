const SHELL_SEAMS = {
  /** 整个外框（顶栏 + 左轨 + 内侧栏 + 主画布 + 右轨 / 伴随卡片）。 */
  frame: "shell.frame",
  /** 顶栏。 */
  titlebar: "shell.titlebar",
  /** 顶栏上的一个图标按钮。 */
  titlebarButton: "shell.titlebar.button",
  /** 顶栏右端的窗口按钮。 */
  windowControls: "shell.titlebar.windowControls",
  /** 左外侧边栏（左轨）。 */
  sidebar: "shell.sidebar",
  /** 左轨上的一个按钮。 */
  sidebarItem: "shell.sidebar.item",
  /** 左内侧边栏的外框（固定展开 / 悬停浮出、面板分层）。 */
  innerSidebar: "shell.innerSidebar",
  /** 主画布（按路由挑视图，见 STAGE_VIEWS）。 */
  main: "shell.main",
  /** 右外侧边栏整条（默认由 core.companion 提供）。 */
  rightRail: "shell.rightRail",
  /** 伴随卡片的外框（默认由 core.companion 提供）。 */
  companion: "shell.companion"
};
const SHELL_SLOTS = {
  /** 工作台右键菜单。context: ContextMenuExtensionProps，按 target.kind 和 scope 选择目标。 */
  contextMenu: "workbench.context-menu",
  /** 顶栏最左（品牌图标 / 内侧栏切换）。 */
  titlebarLeftLeading: "titlebar.leftLeading",
  /** 顶栏左侧按钮组（前后页、机器状态…）。 */
  titlebarLeftActions: "titlebar.leftActions",
  /** 模式切换之后。 */
  titlebarLeftTrailing: "titlebar.leftTrailing",
  /** 顶栏正中（搜索框）。 */
  titlebarCenter: "titlebar.center",
  /** 顶栏右侧状态区（自动归档、系统健康…）。 */
  titlebarStatus: "titlebar.status",
  /** 左轨「更多」菜单里的附加项。 */
  sidebarMoreMenu: "sidebar.moreMenu",
  /** 左轨的置顶区。 */
  sidebarPinned: "sidebar.pinned",
  /** 左轨底部的附加按钮。 */
  sidebarFooterExtra: "sidebar.footerExtra",
  /** 悬浮在主画布上、不占布局的浮层（全局弹窗的宿主等）。 */
  stageOverlay: "stage.overlay",
  /**
   * 左内侧边栏右边浮出的二级面板（收件箱）。和内侧栏在同一个定位容器里：面板 absolute 贴在
   * left = INNER_SIDEBAR_WIDTH（api.ts）处、与内侧栏同高；不论内侧栏固定还是悬浮，它都是浮层、不推主画布。
   * 指针在面板上时用 ctx.shell 的 enterFlyoutSurface / scheduleCloseHoverPanel / retainHoverPanel 挽留悬浮的内侧栏。
   */
  innerSidebarAside: "innerSidebar.aside"
};
const SEARCH_PROVIDERS = "shell.search-providers";
const KEYBINDINGS = "shell.keybindings";
const STAGE_VIEWS = "stage.views";
const MACHINE_SOURCES = "shell.machine-sources";
export {
  KEYBINDINGS,
  MACHINE_SOURCES,
  SEARCH_PROVIDERS,
  SHELL_SEAMS,
  SHELL_SLOTS,
  STAGE_VIEWS
};
