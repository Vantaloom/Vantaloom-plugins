class FlyoutHoverController {
  hoveredRailId = null;
  sidebarDragLocked = false;
  railHovered = false;
  hoverCloseTimer = null;
  sidebarDragUnlockTimer = null;
  railHoverTimer = null;
  retainedHoverKeys = /* @__PURE__ */ new Set();
  hoverHoldChecks = /* @__PURE__ */ new Set();
  railHoverSources = /* @__PURE__ */ new Set();
  pointerInsideFlyout = false;
  onChange;
  isFlyoutMode;
  constructor(options) {
    this.onChange = options.onChange;
    this.isFlyoutMode = options.isFlyoutMode;
  }
  clearHoverTimer() {
    if (this.hoverCloseTimer !== null) {
      clearTimeout(this.hoverCloseTimer);
      this.hoverCloseTimer = null;
    }
  }
  clearRetainedKeys() {
    this.retainedHoverKeys.clear();
  }
  openHoverPanel(railId, hasPanel) {
    if (this.sidebarDragLocked) {
      this.clearHoverTimer();
      return;
    }
    if (!hasPanel) return;
    this.clearHoverTimer();
    this.pointerInsideFlyout = true;
    if (!this.isFlyoutMode()) return;
    if (this.hoveredRailId !== railId) {
      this.hoveredRailId = railId;
      this.onChange();
    }
  }
  enterFlyoutSurface() {
    this.clearHoverTimer();
    this.pointerInsideFlyout = true;
  }
  scheduleCloseHoverPanel(delayMs = 140) {
    this.pointerInsideFlyout = false;
    this.clearHoverTimer();
    if (this.sidebarDragLocked) return;
    if (!this.isFlyoutMode() || this.hoveredRailId === null) return;
    this.hoverCloseTimer = setTimeout(() => {
      this.hoverCloseTimer = null;
      if (this.sidebarDragLocked || this.retainedHoverKeys.size > 0 || this.pointerInsideFlyout || this.isHoverPanelHeld()) {
        return;
      }
      if (this.hoveredRailId !== null) {
        this.hoveredRailId = null;
        this.onChange();
      }
    }, delayMs);
  }
  dismissHoverPanelNow() {
    if (this.sidebarDragLocked) return;
    this.pointerInsideFlyout = false;
    this.clearHoverTimer();
    this.retainedHoverKeys.clear();
    if (this.hoveredRailId !== null) {
      this.hoveredRailId = null;
      this.onChange();
    }
  }
  setSidebarDragLock(locked, graceMs = 260) {
    if (this.sidebarDragUnlockTimer !== null) {
      clearTimeout(this.sidebarDragUnlockTimer);
      this.sidebarDragUnlockTimer = null;
    }
    if (locked) {
      this.clearHoverTimer();
      if (!this.sidebarDragLocked) {
        this.sidebarDragLocked = true;
        this.onChange();
      }
      return;
    }
    if (!this.sidebarDragLocked) return;
    if (graceMs <= 0) {
      this.sidebarDragLocked = false;
      this.onChange();
      this.recheckHoverPanel(120);
      return;
    }
    this.sidebarDragUnlockTimer = setTimeout(() => {
      this.sidebarDragUnlockTimer = null;
      if (!this.sidebarDragLocked) return;
      this.sidebarDragLocked = false;
      this.onChange();
      this.recheckHoverPanel(140);
    }, graceMs);
  }
  holdHoverPanelWhile(check) {
    this.hoverHoldChecks.add(check);
    return () => {
      this.hoverHoldChecks.delete(check);
    };
  }
  recheckHoverPanel(delayMs = 120) {
    if (!this.pointerInsideFlyout) {
      this.scheduleCloseHoverPanel(delayMs);
    }
  }
  retainHoverPanel(key, retain) {
    if (retain) {
      this.retainedHoverKeys.add(key);
      this.clearHoverTimer();
    } else {
      this.retainedHoverKeys.delete(key);
      if (this.retainedHoverKeys.size === 0 && !this.pointerInsideFlyout) {
        this.scheduleCloseHoverPanel(90);
      }
    }
  }
  setRailHover(source, inside) {
    if (inside) {
      this.railHoverSources.add(source);
      if (this.railHoverTimer !== null) {
        clearTimeout(this.railHoverTimer);
        this.railHoverTimer = null;
      }
      if (!this.railHovered) {
        this.railHovered = true;
        this.onChange();
      }
      return;
    }
    this.railHoverSources.delete(source);
    if (this.railHoverSources.size > 0 || this.railHoverTimer !== null) return;
    this.railHoverTimer = setTimeout(() => {
      this.railHoverTimer = null;
      if (this.railHoverSources.size === 0 && this.railHovered) {
        this.railHovered = false;
        this.onChange();
      }
    }, 120);
  }
  dispose() {
    this.clearHoverTimer();
    if (this.sidebarDragUnlockTimer !== null) {
      clearTimeout(this.sidebarDragUnlockTimer);
      this.sidebarDragUnlockTimer = null;
    }
    if (this.railHoverTimer !== null) {
      clearTimeout(this.railHoverTimer);
      this.railHoverTimer = null;
    }
  }
  isHoverPanelHeld() {
    for (const check of this.hoverHoldChecks) {
      if (check()) return true;
    }
    return false;
  }
}
export {
  FlyoutHoverController
};
