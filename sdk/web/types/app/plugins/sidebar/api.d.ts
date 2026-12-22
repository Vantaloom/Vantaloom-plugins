export { ActionRow, CollapsibleRegion, FOLDER_ANCHOR_X, FolderRow, folderTreeNode, GuideIndent, HeaderIconButton, ListRow, PanelHeaderSeam, RowHoverButton, Section, StateDot, TREE_DOT_X, TreeList, type TreeNode, useFlyoutRetain, } from "./primitives";
/** 「…」视图菜单（排序 / 筛选 / 分组 / 属性可见性 / 紧凑视图）：会话、工程、审查、终端共用；配置是 ViewConfig，视图存在后端界面状态（ViewConfig.state，L73）。 */
export { type FilterCategory, useSavedView, type ViewConfig, ViewMenu, type ViewState } from "./view-menu";
