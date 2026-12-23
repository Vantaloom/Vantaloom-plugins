import * as React from "react";
import { Service } from "cordis";
import { announce, ask, tellAll } from "../notify";
import { latestById, useWorkbench } from "../ui-registry";
import { TABS_DEFAULT_RATIO, TabsLayoutStore } from "./tabs-layout-store";
const EMPTY_GROUP = { tabs: [], activeId: null };
class TabsService extends Service {
  static provide = "tabs";
  listeners = /* @__PURE__ */ new Set();
  snCounter = 0;
  idCounter = 0;
  kinds = [];
  kindsSnapshot = [];
  groups = /* @__PURE__ */ new Map();
  focusedGroup = null;
  /** 有几处正收着标签（holdTabs）。 */
  holding = 0;
  /** 上一页留下来、种类还没登记的标签。 */
  awaiting = /* @__PURE__ */ new Set();
  log;
  layoutStore;
  constructor(ctx, log) {
    super(ctx, "tabs");
    this.log = (message) => log?.("tabs", message);
    this.layoutStore = new TabsLayoutStore({
      onChange: () => this.emit(),
      log: this.log
    });
    ctx.on("backend/account-switched", (_next, prev) => {
      if (prev !== "local") {
        this.resetAllGroups();
      }
    });
  }
  resetAllGroups = () => {
    this.groups.clear();
    this.awaiting.clear();
    this.focusedGroup = null;
    this.layoutStore.restore({ open: false, maximized: false, ratio: TABS_DEFAULT_RATIO });
    this.emit();
  };
  subscribe = (listener) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };
  emit(groupId) {
    if (groupId) {
      const group = this.groups.get(groupId);
      if (group) group.snapshot = null;
    }
    tellAll(this.listeners, "the tabs");
  }
  registerKind(option) {
    const sn = ++this.snCounter;
    this.ctx.effect(() => {
      const rec = { ...option, sn, order: option.order ?? 100 };
      this.kinds.push(rec);
      this.kinds.sort((a, b) => (a.order ?? 100) - (b.order ?? 100) || a.sn - b.sn);
      this.kindsSnapshot = latestById(this.kinds, (k) => k.id);
      for (const group of this.groups.values()) {
        for (const tab of group.tabs) if (tab.kind === rec.id) this.awaiting.delete(tab.id);
        group.snapshot = null;
      }
      this.emit();
      return () => {
        const idx = this.kinds.indexOf(rec);
        if (idx >= 0) this.kinds.splice(idx, 1);
        this.kindsSnapshot = latestById(this.kinds, (k) => k.id);
        if (this.holding > 0 && !rec.reopensItself) for (const group of this.groups.values()) group.snapshot = null;
        else this.closeOrphans((kind) => kind === rec.id);
        this.emit();
      };
    }, `tabs.kind(${option.id})`);
  }
  /** 关掉种类已经没人提供的标签。 */
  closeOrphans(among) {
    for (const [groupId, group] of this.groups) {
      const doomed = group.tabs.filter((t) => among(t.kind) && !this.awaiting.has(t.id) && !this.kinds.some((k) => k.id === t.kind));
      for (const tab of doomed) this.removeTab(groupId, group, tab.id);
      group.snapshot = null;
    }
  }
  /**
   * 插件启停、换版本的这段时间，标签种类可能撤掉又回来，标签先收着不关。返回的函数在做完后调用：到那时还没回来的种类，标签才关。
   * @internal
   */
  holdTabs() {
    this.holding += 1;
    let held = true;
    return () => {
      if (!held) return;
      held = false;
      this.holding -= 1;
      if (this.holding > 0) return;
      this.closeOrphans(() => true);
      this.emit();
    };
  }
  /**
   * 开着的标签，给整页重新打开后的 restoreTabs。插件自己会重新开的和变不成 JSON 的不在里面。
   * @internal
   */
  saveTabs() {
    const saved = [];
    for (const [groupId, group] of this.groups) {
      const tabs = group.tabs.filter((tab) => !this.getKind(tab.kind)?.reopensItself && this.storable(tab));
      if (tabs.length > 0) saved.push({ groupId, tabs, activeId: group.activeId, recent: group.recent });
    }
    return JSON.stringify(saved);
  }
  storable(tab) {
    try {
      JSON.stringify(tab.params);
      return true;
    } catch (error) {
      this.log(`标签留不到下一页（${tab.kind}）：${error instanceof Error ? error.message : String(error)}`);
      return false;
    }
  }
  /**
   * 放回上一页的标签。种类由各插件陆续登记，登记了才显示。
   * @internal
   */
  restoreTabs(saved) {
    for (const { groupId, tabs, activeId, recent } of JSON.parse(saved)) {
      const group = this.group(groupId);
      group.tabs.unshift(...tabs);
      group.activeId ??= activeId;
      group.recent.push(...recent);
      for (const tab of tabs) if (!this.getKind(tab.kind)) this.awaiting.add(tab.id);
      group.snapshot = null;
    }
    this.emit();
  }
  getKinds = () => this.kindsSnapshot;
  getKind = (kindId) => this.kindsSnapshot.find((k) => k.id === kindId);
  titleOf = (tab) => {
    const kind = this.getKind(tab.kind);
    const own = ask(() => kind?.titleOf?.(tab), `titleOf of the tab kind ${tab.kind}`, void 0);
    if (own ?? tab.title) return own ?? tab.title ?? "";
    const title = kind?.title;
    return (typeof title === "function" ? ask(title, `the title of the tab kind ${tab.kind}`, void 0) : title) ?? tab.kind;
  };
  group(groupId) {
    let group = this.groups.get(groupId);
    if (!group) {
      group = { tabs: [], activeId: null, recent: [], snapshot: null };
      this.groups.set(groupId, group);
    }
    return group;
  }
  getGroup = (groupId) => {
    const group = this.groups.get(groupId);
    if (!group) return EMPTY_GROUP;
    if (!group.snapshot) {
      const tabs = group.tabs.filter((tab) => this.getKind(tab.kind));
      const shown = (id) => tabs.some((tab) => tab.id === id);
      const activeId = group.activeId === null || shown(group.activeId) ? group.activeId : group.recent.find(shown) ?? null;
      group.snapshot = { tabs, activeId };
    }
    return group.snapshot;
  };
  getGroupIds = () => [...this.groups.keys()];
  ensureGroup = (groupId) => {
    this.group(groupId);
  };
  showLauncher = (groupId) => {
    const group = this.group(groupId);
    if (group.activeId === null) return;
    group.activeId = null;
    this.emit(groupId);
  };
  setFocusedGroup = (groupId) => {
    this.focusedGroup = groupId;
  };
  getFocusedGroup = () => this.focusedGroup;
  nextId() {
    this.idCounter += 1;
    return `tab-${Date.now().toString(36)}-${this.idCounter}`;
  }
  open = (groupId, kindId, options = {}) => {
    const kind = this.getKind(kindId);
    if (!kind || kind.disabled) return null;
    const group = this.group(groupId);
    const activate = options.activate ?? true;
    const existing = group.tabs.find(
      (t) => t.kind === kindId && (options.key !== void 0 ? t.key === options.key : kind.singleton !== false)
    );
    if (options.replace && this.blockedReason(group, options.replace)) {
      options = { ...options, replace: void 0 };
    }
    if (existing && existing.id !== options.replace) {
      if (options.replace) this.removeTab(groupId, group, options.replace);
      if (activate) this.setActive(group, existing.id);
      this.emit(groupId);
      return existing.id;
    }
    const tab = {
      id: this.nextId(),
      kind: kindId,
      title: options.title,
      params: options.params,
      key: options.key
    };
    const replaceIdx = options.replace ? group.tabs.findIndex((t) => t.id === options.replace) : -1;
    if (replaceIdx >= 0) {
      const old = group.tabs[replaceIdx];
      group.tabs[replaceIdx] = tab;
      group.recent = group.recent.filter((id) => id !== old.id);
      if (group.activeId === old.id) group.activeId = null;
      this.notifyClosed(groupId, old);
    } else {
      const activeIdx = group.tabs.findIndex((t) => t.id === group.activeId);
      const at = options.position === "end" || activeIdx < 0 ? group.tabs.length : activeIdx + 1;
      group.tabs.splice(at, 0, tab);
    }
    if (activate) this.setActive(group, tab.id);
    this.log(`打开标签 -> ${this.titleOf(tab)}`);
    this.emit(groupId);
    return tab.id;
  };
  setActive(group, tabId) {
    group.activeId = tabId;
    group.recent = [tabId, ...group.recent.filter((id) => id !== tabId)].slice(0, 32);
  }
  removeTab(groupId, group, tabId) {
    const idx = group.tabs.findIndex((t) => t.id === tabId);
    if (idx < 0) return;
    const [removed] = group.tabs.splice(idx, 1);
    group.recent = group.recent.filter((id) => id !== tabId);
    if (removed) this.notifyClosed(groupId, removed);
    if (group.activeId === tabId) {
      const back = group.recent.find((id) => group.tabs.some((t) => t.id === id));
      const neighbor = group.tabs[idx] ?? group.tabs[idx - 1];
      group.activeId = back ?? neighbor?.id ?? null;
    }
  }
  notifyClosed(groupId, tab) {
    const onClose = this.getKind(tab.kind)?.onClose;
    if (!onClose) return;
    try {
      onClose(tab, groupId);
    } catch (error) {
      this.log(`标签收尾出错（${tab.kind}）：${error instanceof Error ? error.message : String(error)}`);
    }
  }
  blockedReason(group, tabId) {
    const tab = group.tabs.find((t) => t.id === tabId);
    if (!tab) return null;
    return ask(() => this.getKind(tab.kind)?.closeBlocked?.(tab), `closeBlocked of the tab kind ${tab.kind}`, null) ?? null;
  }
  closeBlock = (groupId, tabId) => {
    const group = this.groups.get(groupId);
    return group ? this.blockedReason(group, tabId) : null;
  };
  accentOf = (tab) => ask(() => this.getKind(tab.kind)?.accentOf?.(tab), `accentOf of the tab kind ${tab.kind}`, null) ?? null;
  close = (groupId, tabId) => {
    const group = this.groups.get(groupId);
    const tab = group?.tabs.find((t) => t.id === tabId);
    if (!group || !tab) return;
    const blocked = this.blockedReason(group, tabId);
    if (blocked) {
      this.log(`没关「${this.titleOf(tab)}」：${blocked.reason}`);
      announce(this.ctx, "tabs/close-blocked", groupId, tab, blocked);
      return;
    }
    this.removeTab(groupId, group, tabId);
    this.log(`关闭标签 -> ${this.titleOf(tab)}`);
    this.emit(groupId);
  };
  closeOthers = (groupId, tabId) => {
    const group = this.groups.get(groupId);
    if (!group) return;
    for (const tab of group.tabs.filter((t) => t.id !== tabId)) {
      if (!this.blockedReason(group, tab.id)) this.removeTab(groupId, group, tab.id);
    }
    if (group.tabs.some((t) => t.id === tabId)) this.setActive(group, tabId);
    this.emit(groupId);
  };
  closeToRight = (groupId, tabId) => {
    const group = this.groups.get(groupId);
    if (!group) return;
    const idx = group.tabs.findIndex((t) => t.id === tabId);
    if (idx < 0) return;
    for (const tab of group.tabs.slice(idx + 1)) {
      if (!this.blockedReason(group, tab.id)) this.removeTab(groupId, group, tab.id);
    }
    this.emit(groupId);
  };
  activate = (groupId, tabId) => {
    const group = this.groups.get(groupId);
    if (!group || group.activeId === tabId || !group.tabs.some((t) => t.id === tabId)) return;
    this.setActive(group, tabId);
    this.emit(groupId);
  };
  activateAt = (groupId, index) => {
    const group = this.groups.get(groupId);
    const tab = group?.tabs[Math.min(index, (group?.tabs.length ?? 1) - 1)];
    if (tab) this.activate(groupId, tab.id);
  };
  cycle = (groupId, delta) => {
    const group = this.groups.get(groupId);
    if (!group || group.tabs.length === 0) return;
    const idx = group.tabs.findIndex((t) => t.id === group.activeId);
    const from = idx < 0 ? delta > 0 ? -1 : 0 : idx;
    const next = group.tabs[(from + delta + group.tabs.length) % group.tabs.length];
    if (next) this.activate(groupId, next.id);
  };
  move = (groupId, tabId, toIndex) => {
    const group = this.groups.get(groupId);
    if (!group) return;
    const from = group.tabs.findIndex((t) => t.id === tabId);
    if (from < 0) return;
    const to = Math.max(0, Math.min(group.tabs.length - 1, toIndex));
    if (from === to) return;
    const [tab] = group.tabs.splice(from, 1);
    group.tabs.splice(to, 0, tab);
    this.emit(groupId);
  };
  update = (groupId, tabId, patch) => {
    const group = this.groups.get(groupId);
    const idx = group?.tabs.findIndex((t) => t.id === tabId) ?? -1;
    if (!group || idx < 0) return;
    group.tabs[idx] = { ...group.tabs[idx], ...patch };
    this.emit(groupId);
  };
  duplicate = (groupId, tabId) => {
    const group = this.groups.get(groupId);
    const idx = group?.tabs.findIndex((t) => t.id === tabId) ?? -1;
    if (!group || idx < 0) return;
    const source = group.tabs[idx];
    const tab = { ...source, id: this.nextId(), key: void 0 };
    group.tabs.splice(idx + 1, 0, tab);
    this.setActive(group, tab.id);
    this.emit(groupId);
  };
  getLayout = () => this.layoutStore.getLayout();
  setPaneOpen = (open) => this.layoutStore.setPaneOpen(open);
  togglePane = () => this.layoutStore.togglePane();
  setMaximized = (maximized) => this.layoutStore.setMaximized(maximized);
  toggleMaximized = () => this.layoutStore.toggleMaximized();
  setFits = (fits) => this.layoutStore.setFits(fits);
  setPeek = (peek) => this.layoutStore.setPeek(peek);
  setRatio = (ratio) => this.layoutStore.setRatio(ratio);
  /** 回填记住的布局（core.tabs 从后端界面状态取来；不记活动日志）。 */
  restoreLayout = (saved) => this.layoutStore.restore(saved);
}
function useTabGroup(groupId) {
  const ctx = useWorkbench();
  const tabs = React.useMemo(() => ctx.tabs, [ctx]);
  const subscribe = React.useCallback((listener) => tabs.subscribe(listener), [tabs]);
  const get = React.useCallback(() => tabs.getGroup(groupId), [tabs, groupId]);
  return React.useSyncExternalStore(subscribe, get, get);
}
function useTabKinds() {
  const ctx = useWorkbench();
  const tabs = React.useMemo(() => ctx.tabs, [ctx]);
  const subscribe = React.useCallback((listener) => tabs.subscribe(listener), [tabs]);
  const getKinds = React.useCallback(() => tabs.getKinds(), [tabs]);
  return React.useSyncExternalStore(subscribe, getKinds, getKinds);
}
function useTabsLayout() {
  const ctx = useWorkbench();
  const tabs = React.useMemo(() => ctx.tabs, [ctx]);
  const subscribe = React.useCallback((listener) => tabs.subscribe(listener), [tabs]);
  const getLayout = React.useCallback(() => tabs.getLayout(), [tabs]);
  return React.useSyncExternalStore(subscribe, getLayout, getLayout);
}
export {
  TABS_DEFAULT_RATIO,
  TabsService,
  useTabGroup,
  useTabKinds,
  useTabsLayout
};
