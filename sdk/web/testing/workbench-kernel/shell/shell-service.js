import * as React from "react";
import { Service } from "cordis";
import { tellAll } from "../notify";
import { latestById, useWorkbench } from "../ui-registry";
import {
  COMPANION_DEFAULT_WIDTH,
  COMPANION_MIN_WIDTH,
  dispatchNativeWindowAction,
  readDocumentTheme,
  syncDocumentThemeClass
} from "./desktop-window-bridge";
import { FlyoutHoverController } from "./flyout-hover-controller";
class ShellService extends Service {
  static provide = "shell";
  listeners = /* @__PURE__ */ new Set();
  snCounter = 0;
  logCounter = 0;
  railRecords = [];
  companionRecords = [];
  companionOpenId = null;
  /** 用户拖过的宽度由 core.companion 存在后端界面状态里、开局回填（setCompanionWidth）；内核不存。 */
  companionWidth = COMPANION_DEFAULT_WIDTH;
  companionFits = true;
  companionPeek = false;
  theme = readDocumentTheme();
  sidebarOpen = true;
  innerSidebarPinned = false;
  innerSidebarFits = true;
  activePanelRailId = "home";
  preferredRailId = "home";
  activeRailId = "home";
  maximized = false;
  searchOpen = false;
  history = ["/factory/overview"];
  historyIndex = 0;
  activities = [];
  cachedSnapshot = null;
  flyout;
  constructor(ctx) {
    super(ctx, "shell");
    this.flyout = new FlyoutHoverController({
      onChange: () => this.emitChange(),
      isFlyoutMode: () => this.innerSidebarFlyout()
    });
    syncDocumentThemeClass(this.theme);
    this.record("kernel", "Cordis 前端微内核已就绪");
    this.ctx.on("backend/account-switched", () => {
      this.flyout.clearHoverTimer();
      this.flyout.clearRetainedKeys();
      this.flyout.hoveredRailId = null;
      this.searchOpen = false;
      this.companionOpenId = null;
      this.companionPeek = false;
      this.preferredRailId = this.activeRailId = this.activePanelRailId = "home";
      this.sidebarOpen = true;
      this.history = ["/factory/overview"];
      this.historyIndex = 0;
      this.activities = [];
      this.emitChange();
    });
    this.ctx.effect(
      () => () => {
        this.flyout.dispose();
      },
      "shell.timers"
    );
  }
  subscribe = (listener) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };
  emitChange() {
    this.cachedSnapshot = null;
    tellAll(this.listeners, "the shell state");
  }
  record(source, message) {
    const now = /* @__PURE__ */ new Date();
    const pad = (n) => String(n).padStart(2, "0");
    const time = `${pad(now.getHours())}:${pad(now.getMinutes())}:${pad(now.getSeconds())}`;
    this.activities = [
      { id: ++this.logCounter, time, source, message },
      ...this.activities.slice(0, 29)
    ];
    this.emitChange();
  }
  rails() {
    return latestById(this.railRecords, (r) => r.id);
  }
  companions = () => latestById(this.companionRecords, (r) => r.id);
  registerRailItem(option) {
    const sn = ++this.snCounter;
    const sectionOrder = (s) => s === "primary" ? 1 : s === "pinned" ? 2 : 3;
    const reconcileActive = () => {
      if (!this.rails().some((r) => r.id === this.activeRailId)) {
        this.activeRailId = this.rails().find((r) => (r.kind ?? "nav") === "nav")?.id ?? "home";
      }
      if (!this.rails().some((r) => r.id === this.activePanelRailId && Boolean(r.panel))) {
        this.activePanelRailId = this.rails().find((r) => Boolean(r.panel))?.id ?? "home";
      }
    };
    this.ctx.effect(() => {
      const rec = { ...option, sn, order: option.order ?? 100 };
      this.railRecords.push(rec);
      this.railRecords.sort(
        (a, b) => sectionOrder(a.section) - sectionOrder(b.section) || (a.order ?? 100) - (b.order ?? 100) || a.sn - b.sn
      );
      if (option.id === this.preferredRailId) {
        this.activeRailId = option.id;
        if (option.panel) this.activePanelRailId = option.id;
      }
      reconcileActive();
      this.emitChange();
      return () => {
        const idx = this.railRecords.indexOf(rec);
        if (idx >= 0) this.railRecords.splice(idx, 1);
        if (this.flyout.hoveredRailId === rec.id && !this.rails().some((r) => r.id === rec.id)) {
          this.flyout.hoveredRailId = null;
        }
        reconcileActive();
        this.emitChange();
      };
    }, `shell.rail(${option.id})`);
  }
  registerCompanionItem(option) {
    const sn = ++this.snCounter;
    this.ctx.effect(() => {
      const rec = { ...option, sn, order: option.order ?? 100 };
      this.companionRecords.push(rec);
      this.companionRecords.sort((a, b) => (a.order ?? 100) - (b.order ?? 100) || a.sn - b.sn);
      this.emitChange();
      return () => {
        const idx = this.companionRecords.indexOf(rec);
        if (idx >= 0) this.companionRecords.splice(idx, 1);
        this.emitChange();
      };
    }, `shell.companion(${option.id})`);
  }
  companionShown(id) {
    return this.companionOpenId === id && (this.companionFits || this.companionPeek);
  }
  toggleCompanion = (id) => {
    if (this.flyout.sidebarDragLocked) return;
    if (this.companionShown(id)) this.closeCompanion();
    else this.openCompanion(id);
  };
  openCompanion = (id) => {
    const item = this.companions().find((r) => r.id === id);
    if (!item || this.companionShown(id)) return;
    this.companionOpenId = id;
    this.companionPeek = !this.companionFits;
    this.record("companion", `展开右侧卡片 -> ${item.label}`);
    this.emitChange();
  };
  closeCompanion = () => {
    if (this.companionOpenId === null && !this.companionPeek) return;
    this.companionOpenId = null;
    this.companionPeek = false;
    this.record("companion", "收起右侧卡片");
    this.emitChange();
  };
  setCompanionPeek = (peek) => {
    if (!peek && this.flyout.sidebarDragLocked) return;
    const next = peek && this.companionOpenId !== null && !this.companionFits;
    if (next !== this.companionPeek) {
      this.companionPeek = next;
      this.emitChange();
    }
  };
  setCompanionFits = (fits) => {
    if (fits === this.companionFits) return;
    this.companionFits = fits;
    if (fits) this.companionPeek = false;
    this.emitChange();
  };
  setCompanionWidth = (width) => {
    const next = Math.round(width);
    if (Number.isFinite(next) && next !== this.companionWidth) {
      this.companionWidth = next;
      this.emitChange();
    }
  };
  selectRailItem = (railId) => {
    if (this.flyout.sidebarDragLocked) return;
    const item = this.rails().find((r) => r.id === railId);
    if (!item) return;
    item.onSelect?.(this.ctx);
    if ((item.kind ?? "nav") === "nav" && item.panel) this.toggleRailPanel(item);
  };
  toggleRailPanel(item) {
    this.flyout.clearHoverTimer();
    this.flyout.clearRetainedKeys();
    if (!this.sidebarOpen) this.sidebarOpen = true;
    const show = () => {
      this.activePanelRailId = item.id;
      this.activeRailId = item.id;
      this.preferredRailId = item.id;
      this.innerSidebarPinned = true;
    };
    if (this.innerSidebarFits) {
      if (this.innerSidebarPinned && this.activePanelRailId === item.id) {
        this.innerSidebarPinned = false;
        this.record("rail", `收起左内侧边栏（${item.label}）`);
      } else {
        show();
        this.record("rail", `展开左内侧边栏 -> ${item.label}`);
      }
      this.flyout.hoveredRailId = null;
    } else if (this.innerSidebarPinned && this.flyout.hoveredRailId === item.id) {
      this.innerSidebarPinned = false;
      this.flyout.hoveredRailId = null;
      this.record("rail", `收起左内侧边栏（${item.label}）`);
    } else {
      show();
      this.flyout.hoveredRailId = item.id;
      this.record("rail", `展开左内侧边栏 -> ${item.label}（宽度不够，叠在主画布上）`);
    }
    this.emitChange();
  }
  innerSidebarFlyout = () => !(this.innerSidebarPinned && this.innerSidebarFits);
  openHoverPanel = (railId) => {
    const item = this.rails().find((r) => r.id === railId);
    this.flyout.openHoverPanel(railId, Boolean(item?.panel));
  };
  enterFlyoutSurface = () => this.flyout.enterFlyoutSurface();
  scheduleCloseHoverPanel = (delayMs = 140) => this.flyout.scheduleCloseHoverPanel(delayMs);
  dismissHoverPanelNow = () => this.flyout.dismissHoverPanelNow();
  setSidebarDragLock = (locked, graceMs = 260) => this.flyout.setSidebarDragLock(locked, graceMs);
  holdHoverPanelWhile = (check) => this.flyout.holdHoverPanelWhile(check);
  recheckHoverPanel = (delayMs = 120) => this.flyout.recheckHoverPanel(delayMs);
  retainHoverPanel = (key, retain) => this.flyout.retainHoverPanel(key, retain);
  setRailHover = (source, inside) => this.flyout.setRailHover(source, inside);
  toggleInnerSidebarPinned = () => {
    this.flyout.clearHoverTimer();
    if (!this.sidebarOpen) this.sidebarOpen = true;
    if (!this.innerSidebarFits) {
      if (this.innerSidebarPinned && this.flyout.hoveredRailId !== null) {
        this.innerSidebarPinned = false;
        this.flyout.hoveredRailId = null;
        this.flyout.clearRetainedKeys();
        this.record("shell", "收起左内侧边栏（转为悬停浮出模式）");
        this.emitChange();
        return;
      }
      const hovered = this.rails().find((r) => r.id === this.flyout.hoveredRailId && Boolean(r.panel));
      const target = hovered ?? this.rails().find((r) => r.id === this.activePanelRailId && Boolean(r.panel));
      if (hovered) {
        this.activePanelRailId = hovered.id;
        this.activeRailId = hovered.id;
        this.preferredRailId = hovered.id;
      }
      this.innerSidebarPinned = true;
      this.flyout.hoveredRailId = target?.id ?? null;
      this.record("shell", "固定展开左内侧边栏（宽度不够，先叠在主画布上）");
      this.emitChange();
      return;
    }
    const nextPinned = !this.innerSidebarPinned;
    if (nextPinned && this.flyout.hoveredRailId) {
      const hoveredItem = this.rails().find((r) => r.id === this.flyout.hoveredRailId);
      if (hoveredItem?.panel) {
        this.activePanelRailId = hoveredItem.id;
        this.activeRailId = hoveredItem.id;
        this.preferredRailId = hoveredItem.id;
      }
    }
    this.innerSidebarPinned = nextPinned;
    this.flyout.hoveredRailId = null;
    this.flyout.clearRetainedKeys();
    this.record("shell", nextPinned ? "固定展开左内侧边栏" : "收起左内侧边栏（转为悬停浮出模式）");
    this.emitChange();
  };
  setInnerSidebarPinned = (pinned) => {
    if (this.innerSidebarPinned === pinned) return;
    this.flyout.clearHoverTimer();
    this.innerSidebarPinned = pinned;
    if (!pinned) {
      this.flyout.hoveredRailId = null;
      this.flyout.clearRetainedKeys();
    }
    this.emitChange();
  };
  toggleSidebar = () => this.toggleInnerSidebarPinned();
  setInnerSidebarFits = (fits) => {
    if (fits === this.innerSidebarFits) return;
    this.innerSidebarFits = fits;
    if (this.innerSidebarPinned && this.sidebarOpen) {
      this.flyout.clearHoverTimer();
      this.flyout.hoveredRailId = null;
    }
    this.emitChange();
  };
  setSidebarOpen = (open) => {
    if (this.sidebarOpen === open) return;
    this.sidebarOpen = open;
    if (!open) {
      this.flyout.hoveredRailId = null;
      this.flyout.clearHoverTimer();
    }
    this.record("shell", open ? "显示左外侧边栏" : "隐藏左外侧边栏");
    this.emitChange();
  };
  toggleTheme = () => {
    this.theme = this.theme === "dark" ? "light" : "dark";
    syncDocumentThemeClass(this.theme);
    this.record("shell", `切换外观主题 -> ${this.theme === "dark" ? "深色" : "浅色"}`);
    this.emitChange();
  };
  setTheme = (theme) => {
    if (this.theme === theme) return;
    this.theme = theme;
    syncDocumentThemeClass(this.theme);
    this.emitChange();
  };
  toggleSearch = () => {
    this.searchOpen = !this.searchOpen;
    if (this.searchOpen) this.dismissHoverPanelNow();
    this.record("shell", this.searchOpen ? "打开全局快速搜索面板" : "关闭全局快速搜索面板");
    this.emitChange();
  };
  setSearchOpen = (open) => {
    if (this.searchOpen === open) return;
    this.searchOpen = open;
    if (open) this.dismissHoverPanelNow();
    this.emitChange();
  };
  navigate = (route) => {
    if (this.history[this.historyIndex] === route) return;
    const nextStack = [...this.history.slice(0, this.historyIndex + 1), route];
    this.history = nextStack;
    this.historyIndex = nextStack.length - 1;
    this.emitChange();
  };
  back = () => {
    if (this.historyIndex <= 0) return;
    this.historyIndex -= 1;
    this.record("nav", `后退 -> ${this.history[this.historyIndex] ?? "/"}`);
    this.emitChange();
  };
  forward = () => {
    if (this.historyIndex >= this.history.length - 1) return;
    this.historyIndex += 1;
    this.record("nav", `前进 -> ${this.history[this.historyIndex] ?? "/"}`);
    this.emitChange();
  };
  /**
   * 看到哪里了，给整页重新打开后的 restorePlace。
   * @internal
   */
  savePlace() {
    const start = Math.max(0, this.historyIndex - 64);
    const place = {
      history: this.history.slice(start, start + 96).map((route) => route.split(/[?#]/)[0] || "/"),
      historyIndex: this.historyIndex - start,
      rail: this.preferredRailId,
      sidebarOpen: this.sidebarOpen,
      companion: this.companionOpenId
    };
    return JSON.stringify(place);
  }
  /**
   * 回到上一页看的地方。左栏的面板由各插件陆续登记，登记了才切过去。
   * @internal
   */
  restorePlace(saved) {
    let place;
    try {
      place = JSON.parse(saved);
    } catch {
      return;
    }
    if (!Array.isArray(place?.history) || !place.history.every((route) => typeof route === "string" && route.startsWith("/")) || !Number.isInteger(place.historyIndex) || !place.history[place.historyIndex] || typeof place.rail !== "string") return;
    this.sidebarOpen = place.sidebarOpen !== false;
    this.companionOpenId = typeof place.companion === "string" ? place.companion : null;
    this.companionPeek = false;
    const rail = this.rails().find((r) => r.id === place.rail);
    if (rail) {
      this.activeRailId = rail.id;
      if (rail.panel) this.activePanelRailId = rail.id;
    }
    this.history = place.history;
    this.historyIndex = place.historyIndex;
    this.preferredRailId = place.rail;
    this.emitChange();
  }
  windowAction = (op) => {
    const handledNatively = dispatchNativeWindowAction(op, (err) => {
      this.record("window", `原生窗口操作失败 (${op}): ${err instanceof Error ? err.message : String(err)}`);
    });
    if (handledNatively) return;
    if (op === "toggle-maximise") {
      this.maximized = !this.maximized;
      this.record("window", this.maximized ? "窗口最大化（预览态）" : "窗口还原（预览态）");
      this.emitChange();
    } else if (op === "minimise") {
      this.record("window", "触发最小化按钮（桌面壳环境下调用原生最小化）");
    } else if (op === "close") {
      this.record("window", "触发关闭窗口按钮（桌面壳环境下关闭原生窗口）");
    }
  };
  getSnapshot = () => {
    if (!this.cachedSnapshot) {
      this.cachedSnapshot = {
        theme: this.theme,
        sidebarOpen: this.sidebarOpen,
        innerSidebarPinned: this.innerSidebarPinned,
        innerSidebarFits: this.innerSidebarFits,
        railHovered: this.flyout.railHovered,
        hoveredRailId: this.flyout.hoveredRailId,
        activePanelRailId: this.activePanelRailId,
        activeRailId: this.activeRailId,
        railItems: this.rails(),
        maximized: this.maximized,
        searchOpen: this.searchOpen,
        currentRoute: this.history[this.historyIndex] ?? "/",
        canBack: this.historyIndex > 0,
        canForward: this.historyIndex < this.history.length - 1,
        activities: this.activities,
        companionItems: this.companions(),
        companionOpenId: this.companionOpenId,
        companionWidth: this.companionWidth,
        companionFits: this.companionFits,
        companionPeek: this.companionPeek,
        sidebarDragLocked: this.flyout.sidebarDragLocked
      };
    }
    return this.cachedSnapshot;
  };
}
function useShellState() {
  const ctx = useWorkbench();
  const shell = React.useMemo(() => ctx.shell, [ctx]);
  const subscribe = React.useCallback((listener) => shell.subscribe(listener), [shell]);
  const getSnapshot = React.useCallback(() => shell.getSnapshot(), [shell]);
  return React.useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
}
export {
  COMPANION_DEFAULT_WIDTH,
  COMPANION_MIN_WIDTH,
  ShellService,
  useShellState
};
