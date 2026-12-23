const CORE_SETTINGS_SERVICE = "coreSettings";
const UI_STATE_SERVICE = "uiState";
const SETTINGS_REVISIONS_TOPIC = "settings.revisions";
const EMPTY_LIST = Object.freeze([]);
function decodeStringList(raw) {
  if (!Array.isArray(raw)) return EMPTY_LIST;
  return raw.every((item) => typeof item === "string") ? raw : raw.filter((item) => typeof item === "string");
}
function toggleListItem(list, item) {
  return list.includes(item) ? list.filter((other) => other !== item) : [...list, item];
}
function decodeBoolean(raw, fallback) {
  return typeof raw === "boolean" ? raw : fallback;
}
function parseLegacyJson(raw) {
  if (raw === null) return void 0;
  try {
    return JSON.parse(raw);
  } catch {
    return void 0;
  }
}
function createUiStateHandleForTests(namespace, initial = {}) {
  const values = new Map(Object.entries(initial));
  const listeners = /* @__PURE__ */ new Set();
  const writes = [];
  const notify = () => {
    for (const fn of [...listeners]) fn();
  };
  return {
    namespace,
    writes,
    get: (key) => values.get(key),
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    update: async (key, updater) => {
      const next = updater(values.get(key));
      writes.push({ key, value: next });
      if (next === void 0) values.delete(key);
      else values.set(key, next);
      notify();
      return true;
    },
    synced: () => true,
    /** 模拟后端推来的新值（别的窗口改了）。 */
    set: (key, value) => {
      values.set(key, value);
      notify();
    }
  };
}
function definedEntries(entries) {
  const out = {};
  for (const [key, value] of Object.entries(entries)) {
    if (value !== void 0) out[key] = value;
  }
  return out;
}
export {
  CORE_SETTINGS_SERVICE,
  SETTINGS_REVISIONS_TOPIC,
  UI_STATE_SERVICE,
  createUiStateHandleForTests,
  decodeBoolean,
  decodeStringList,
  definedEntries,
  parseLegacyJson,
  toggleListItem
};
