const COMPANION_SEAMS = {
  /** 右轨上的一个按钮。props: CompanionRailButtonProps */
  railItem: "shell.rightRail.item",
  /** 面板顶部标题行。props: CompanionPanelHeaderProps */
  panelHeader: "companion.panel.header"
};
const COMPANION_SLOTS = {
  /** 右轨底部（按钮列下方，贴底）。context: void */
  railFooter: "rightRail.footer"
};
const companionHeaderActions = (panelId) => `companion.${panelId}.header-actions`;
export {
  COMPANION_SEAMS,
  COMPANION_SLOTS,
  companionHeaderActions
};
