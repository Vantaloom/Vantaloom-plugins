const SETTINGS_DIALOGS = "settings.dialogs";
const settingsPagesList = (dialogId) => `settings.${dialogId}.pages`;
const SETTINGS_PAGE_GROUPS = {
  general: "general",
  agent: "agent",
  resources: "resources"
};
const SETTINGS_DIALOG_IDS = {
  settings: "settings",
  extensions: "extensions",
  help: "help"
};
const SETTINGS_SEAMS = {
  machineBar: "settings.machine-bar"
};
const SETTINGS_EVENTS = {
  open: "settings/open",
  close: "settings/close",
  visibilityChanged: "settings/visibility-changed"
};
export {
  SETTINGS_DIALOGS,
  SETTINGS_DIALOG_IDS,
  SETTINGS_EVENTS,
  SETTINGS_PAGE_GROUPS,
  SETTINGS_SEAMS,
  settingsPagesList
};
