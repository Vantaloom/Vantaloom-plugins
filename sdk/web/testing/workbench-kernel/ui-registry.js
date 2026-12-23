import * as React from "react";
import { Service } from "cordis";
import { ask, tellAll } from "./notify";
const WorkbenchReactContext = React.createContext(null);
const ORIGINAL = /* @__PURE__ */ Symbol.for("cordis.original");
const steadyViews = /* @__PURE__ */ new WeakMap();
function steadyContext(ctx) {
  const known = steadyViews.get(ctx);
  if (known) return known;
  const services = /* @__PURE__ */ new Map();
  const steady = (name, service) => {
    const original = service?.[ORIGINAL];
    if (!original) return service;
    const seen = services.get(name);
    if (seen?.original === original) return seen.service;
    services.set(name, { original, service });
    return service;
  };
  const getService = (name, strict) => steady(name, ctx.get(name, strict));
  const view = new Proxy(ctx, {
    get: (target, prop) => prop === "get" ? getService : steady(prop, Reflect.get(target, prop))
  });
  steadyViews.set(ctx, view);
  steadyViews.set(view, view);
  return view;
}
function useWorkbench() {
  const ctx = React.useContext(WorkbenchReactContext);
  if (!ctx) {
    throw new Error("useWorkbench must be used inside <WorkbenchProvider>");
  }
  return ctx;
}
function useOptionalWorkbench() {
  return React.useContext(WorkbenchReactContext);
}
function latestById(records, idOf) {
  const winner = /* @__PURE__ */ new Map();
  for (const record of records) {
    const id = idOf(record);
    const prev = winner.get(id);
    if (prev === void 0 || record.sn > prev) winner.set(id, record.sn);
  }
  return records.filter((record) => winner.get(idOf(record)) === record.sn);
}
class UIService extends Service {
  static provide = "ui";
  version = 0;
  listeners = /* @__PURE__ */ new Set();
  snCounter = 0;
  seams = /* @__PURE__ */ new Map();
  slots = /* @__PURE__ */ new Map();
  slotSnapshots = /* @__PURE__ */ new Map();
  lists = /* @__PURE__ */ new Map();
  /** `${列表或插槽 id}\n${条目 id}` → 叠在这一条上的包装，按登记先后由里到外。 */
  decorations = /* @__PURE__ */ new Map();
  listSnapshots = /* @__PURE__ */ new Map();
  ownerSnapshots = /* @__PURE__ */ new Map();
  constructor(ctx) {
    super(ctx, "ui");
  }
  subscribe = (listener) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };
  getVersion = () => this.version;
  bump() {
    this.version += 1;
    this.slotSnapshots.clear();
    this.listSnapshots.clear();
    this.ownerSnapshots.clear();
    tellAll(this.listeners, "the interface registry");
  }
  ensureSeam(seamId) {
    let entry = this.seams.get(seamId);
    if (!entry) {
      entry = { rev: 0, overrides: [], wrappers: [] };
      this.seams.set(seamId, entry);
    }
    return entry;
  }
  invalidateSeam(seamId) {
    const entry = this.seams.get(seamId);
    if (entry) {
      entry.resolved = void 0;
      entry.rev += 1;
    }
    this.bump();
  }
  defineSeam(seamId, defaultComponent) {
    this.ctx.effect(() => {
      const entry = this.ensureSeam(seamId);
      entry.defaultComp = defaultComponent;
      this.invalidateSeam(seamId);
      return () => {
        if (entry.defaultComp === defaultComponent) {
          entry.defaultComp = void 0;
          this.invalidateSeam(seamId);
        }
      };
    }, `ui.defineSeam(${seamId})`);
  }
  override(seamId, component, priority = 100) {
    const sn = ++this.snCounter;
    this.ctx.effect(() => {
      const entry = this.ensureSeam(seamId);
      const record = { sn, priority, comp: component };
      entry.overrides.push(record);
      entry.overrides.sort((a, b) => a.priority - b.priority || a.sn - b.sn);
      this.invalidateSeam(seamId);
      return () => {
        const idx = entry.overrides.indexOf(record);
        if (idx >= 0) entry.overrides.splice(idx, 1);
        this.invalidateSeam(seamId);
      };
    }, `ui.override(${seamId})`);
  }
  wrap(seamId, wrapper, priority = 100) {
    const sn = ++this.snCounter;
    this.ctx.effect(() => {
      const entry = this.ensureSeam(seamId);
      const record = { sn, priority, wrap: wrapper };
      entry.wrappers.push(record);
      entry.wrappers.sort((a, b) => a.priority - b.priority || a.sn - b.sn);
      this.invalidateSeam(seamId);
      return () => {
        const idx = entry.wrappers.indexOf(record);
        if (idx >= 0) entry.wrappers.splice(idx, 1);
        this.invalidateSeam(seamId);
      };
    }, `ui.wrap(${seamId})`);
  }
  resolveSeam(seamId) {
    const entry = this.seams.get(seamId);
    if (!entry) return { Component: null, Fallback: null, rev: 0 };
    const baseOverride = entry.overrides.length > 0 ? entry.overrides[entry.overrides.length - 1].comp : entry.defaultComp;
    if (!baseOverride) return { Component: null, Fallback: null, rev: entry.rev };
    if (!entry.resolved) {
      let current = baseOverride;
      for (const item of entry.wrappers) {
        const Inner = current;
        const wrapFn = item.wrap;
        const Wrapped = (props) => wrapFn(Inner, props);
        Wrapped.displayName = `CordisWrap(${seamId})`;
        current = Wrapped;
      }
      entry.resolved = current;
    }
    return {
      Component: entry.resolved,
      Fallback: entry.defaultComp ?? null,
      rev: entry.rev
    };
  }
  contributeSlot(slotId, item) {
    const sn = ++this.snCounter;
    const owner = this.ctx.fiber?.name || "root";
    this.ctx.effect(() => {
      let list = this.slots.get(slotId);
      if (!list) {
        list = [];
        this.slots.set(slotId, list);
      }
      const record = {
        sn,
        id: item.id,
        order: item.order ?? 100,
        owner: item.owner ?? owner,
        render: item.render
      };
      list.push(record);
      list.sort((a, b) => a.order - b.order || a.sn - b.sn);
      this.bump();
      return () => {
        const current = this.slots.get(slotId);
        if (!current) return;
        const idx = current.indexOf(record);
        if (idx >= 0) current.splice(idx, 1);
        this.bump();
      };
    }, `ui.slot(${slotId}:${item.id})`);
  }
  contribute(listId, entry) {
    const sn = ++this.snCounter;
    const owner = this.ctx.fiber?.name || "root";
    const dispose = this.ctx.effect(() => {
      let list = this.lists.get(listId);
      if (!list) {
        list = [];
        this.lists.set(listId, list);
      }
      const record = { sn, owner, entry };
      list.push(record);
      list.sort((a, b) => (a.entry.order ?? 100) - (b.entry.order ?? 100) || a.sn - b.sn);
      this.bump();
      return () => {
        const current = this.lists.get(listId);
        if (!current) return;
        const idx = current.indexOf(record);
        if (idx >= 0) current.splice(idx, 1);
        this.bump();
      };
    }, `ui.contribute(${listId}:${entry.id})`);
    return () => {
      dispose();
    };
  }
  /**
   * 包住列表或插槽里的某一条（不管是谁登记的）：wrap 拿到现在这一条，返回改过的一条——加点东西、换个 render、
   * 有条件地换掉都行。id 不能改。取代 = 用同一个 id 再登记一条；只想在原来的基础上改，用这个。停用插件后自动还原。
   */
  decorate(listOrSlotId, entryId, wrap) {
    const key = `${listOrSlotId}
${entryId}`;
    const record = { sn: ++this.snCounter, wrap };
    this.ctx.effect(() => {
      const stack = [...this.decorations.get(key) ?? [], record].sort((a, b) => a.sn - b.sn);
      this.decorations.set(key, stack);
      this.bump();
      return () => {
        this.decorations.set(key, (this.decorations.get(key) ?? []).filter((item) => item !== record));
        this.bump();
      };
    }, `ui.decorate(${listOrSlotId}:${entryId})`);
  }
  decorated(listOrSlotId, entry) {
    let out = entry;
    for (const { wrap } of this.decorations.get(`${listOrSlotId}
${entry.id}`) ?? []) {
      const inner = out;
      out = { ...ask(() => wrap(inner), `the decoration of ${entry.id} in ${listOrSlotId}`, inner), id: entry.id };
    }
    return out;
  }
  getContributions(listId) {
    let snap = this.listSnapshots.get(listId);
    if (!snap) {
      snap = latestById(this.lists.get(listId) ?? [], (record) => record.entry.id).map(
        (record) => this.decorated(listId, record.entry)
      );
      this.listSnapshots.set(listId, snap);
    }
    return snap;
  }
  getContributionOwners(listId) {
    let snap = this.ownerSnapshots.get(listId);
    if (!snap) {
      snap = new Map(
        latestById(this.lists.get(listId) ?? [], (record) => record.entry.id).map((record) => [record.entry.id, record.owner])
      );
      this.ownerSnapshots.set(listId, snap);
    }
    return snap;
  }
  getSlotItems(slotId) {
    let snap = this.slotSnapshots.get(slotId);
    if (!snap) {
      snap = latestById(this.slots.get(slotId) ?? [], (record) => record.id).map((record) => this.decorated(slotId, record));
      this.slotSnapshots.set(slotId, snap);
    }
    return snap;
  }
}
export {
  UIService,
  WorkbenchReactContext,
  latestById,
  steadyContext,
  useOptionalWorkbench,
  useWorkbench
};
