const TABS_SEAMS = {
  /** 窗格整块（标签条 + 内容）。props: TabsPaneProps */
  pane: "tabs.pane",
  /** 标签条。props: TabsPaneProps */
  strip: "tabs.strip",
  /** 单个标签。props: TabItemProps（自己画标签时记得调 registerRef，滑块与拖动排序靠它量位置） */
  tab: "tabs.tab",
  /** 标签目录（不是标签：点「+」/ Alt+T、或组里没有标签时显示在内容区）。props: NewTabPageProps */
  newTabPage: "tabs.new-tab-page"
};
const TABS_SLOTS = {
  /** 标签条右侧的按钮（铺满 / 收起…）。用 PaneIconButton。context: TabsPaneProps */
  stripActions: "tabs.strip.actions",
  /** 标签右键菜单里的附加项。context: TabMenuContext */
  tabMenu: "tabs.tab.menu",
  /** 标签目录里的分区（搜索框之下、工具列表之上）。context: NewTabSectionContext */
  newTabSections: "tabs.new-tab.sections"
};
const NEW_TAB_ITEM_ATTR = "data-ntp-item";
const TABS_DROP_ATTR = "data-vtl-drop-tabs";
const TABS_DROP_TARGET_ID = "tabs";
function isTabsDropHit(hit, groupId) {
  if (hit.targetId !== TABS_DROP_TARGET_ID) return false;
  const data = hit.data;
  return Boolean(data && data.groupId === groupId);
}
export {
  NEW_TAB_ITEM_ATTR,
  TABS_DROP_ATTR,
  TABS_DROP_TARGET_ID,
  TABS_SEAMS,
  TABS_SLOTS,
  isTabsDropHit
};
