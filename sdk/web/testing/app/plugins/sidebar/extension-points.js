function isSidebarFolderTarget(target) {
  return target.kind === "sidebar.folder" && "expand" in target && typeof target.expand === "function";
}
const SIDEBAR_SEAMS = {
  /** 面板顶部标题行。props: PanelHeaderProps */
  panelHeader: "sidebar.panel.header",
  /** 内侧栏底部账号栏。 */
  accountFooter: "sidebar.account.footer"
};
const SIDEBAR_SLOTS = {
  /** 账号栏下拉菜单（主题项之前）。context: void，内容用 DropdownMenuItem */
  accountMenu: "sidebar.account.menu"
};
export {
  SIDEBAR_SEAMS,
  SIDEBAR_SLOTS,
  isSidebarFolderTarget
};
