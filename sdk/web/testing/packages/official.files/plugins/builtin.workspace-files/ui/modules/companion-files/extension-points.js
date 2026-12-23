const FILES_PANEL_SEAM = "companion.panel.files";
const FILE_NODE_ACTIONS = "companion.files.node-actions";
const FILES_SLOTS = {
  /** 搜索框右边的按钮。context: FilesToolbarContext。 */
  toolbar: "companion.files.toolbar"
};
const FILES_EVENTS = {
  /** 在「文件」卡片里定位到这一项（打开卡片、展开上面的文件夹、选中它）。路径相对工作根，或带工作根的完整路径。 */
  reveal: "companion-files/reveal"
};
export {
  FILES_EVENTS,
  FILES_PANEL_SEAM,
  FILES_SLOTS,
  FILE_NODE_ACTIONS
};
