const TABS_DEFAULT_RATIO = 0.44;
class TabsLayoutStore {
  layout = {
    open: true,
    maximized: false,
    ratio: TABS_DEFAULT_RATIO,
    fits: true,
    peek: false
  };
  onChange;
  log;
  constructor(options) {
    this.onChange = options.onChange;
    this.log = options.log;
  }
  getLayout() {
    return this.layout;
  }
  paneShown() {
    const l = this.layout;
    return l.open && (l.maximized || l.fits || l.peek);
  }
  setPaneOpen(open) {
    this.patch(
      open ? { open, peek: !this.layout.fits && !this.layout.maximized } : { open, maximized: false, peek: false }
    );
    this.log(open ? "展开右侧标签页" : "收起右侧标签页");
  }
  togglePane() {
    this.setPaneOpen(!this.paneShown());
  }
  setMaximized(maximized) {
    this.patch(maximized ? { maximized, open: true, peek: false } : { maximized, peek: false });
    this.log(maximized ? "标签页铺满主画布" : "标签页还原");
  }
  toggleMaximized() {
    this.setMaximized(!this.layout.maximized);
  }
  setFits(fits) {
    this.patch(fits ? { fits, peek: false } : { fits });
  }
  setPeek(peek) {
    const l = this.layout;
    this.patch({ peek: peek && l.open && !l.fits && !l.maximized });
  }
  setRatio(ratio) {
    this.patch({ ratio: Math.round(Math.min(0.9, Math.max(0.15, ratio)) * 1e3) / 1e3 });
  }
  /** 回填记住的布局（不记活动日志；放不下时照旧收起 / 叠放）。 */
  restore(saved) {
    const ratio = Number.isFinite(saved.ratio) ? Math.min(0.9, Math.max(0.15, saved.ratio)) : this.layout.ratio;
    this.patch({
      open: saved.open,
      maximized: saved.maximized,
      ratio,
      peek: saved.open ? this.layout.peek : false
    });
  }
  patch(update) {
    const prev = this.layout;
    const next = { ...prev, ...update };
    if (next.open === prev.open && next.maximized === prev.maximized && next.ratio === prev.ratio && next.fits === prev.fits && next.peek === prev.peek) {
      return;
    }
    this.layout = next;
    this.onChange();
  }
}
export {
  TABS_DEFAULT_RATIO,
  TabsLayoutStore
};
