const FILE_PREVIEWERS = "file-viewer.previewers";
const FILE_QUICK_LISTS = "file-viewer.quick-lists";
const FILE_VIEWER_SLOTS = {
  /** 表头右边的按钮。context: FileTabContext。 */
  headerActions: "file-viewer.header-actions"
};
const FILE_VIEWER_EVENTS = {
  /** 在多标签栏里新建一个独立的单文件差异标签页（从右侧 Git 面板或改动面板右键打开）。 */
  openDiffTab: "file-viewer/open-diff-tab"
};
export {
  FILE_PREVIEWERS,
  FILE_QUICK_LISTS,
  FILE_VIEWER_EVENTS,
  FILE_VIEWER_SLOTS
};
