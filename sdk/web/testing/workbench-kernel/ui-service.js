import { Fragment, jsx } from "react/jsx-runtime";
import * as React from "react";
import {
  PluginViewErrorBoundary,
  SlotItemErrorBoundary
} from "./plugin-error-boundary";
import {
  latestById,
  steadyContext,
  UIService,
  useOptionalWorkbench,
  useWorkbench,
  WorkbenchReactContext
} from "./ui-registry";
function WorkbenchProvider({
  ctx,
  children
}) {
  return /* @__PURE__ */ jsx(WorkbenchReactContext.Provider, { value: steadyContext(ctx), children });
}
function useUIVersion() {
  const ctx = useWorkbench();
  const ui = React.useMemo(() => ctx.ui, [ctx]);
  const subscribe = React.useCallback((listener) => ui.subscribe(listener), [ui]);
  const getVersion = React.useCallback(() => ui.getVersion(), [ui]);
  return React.useSyncExternalStore(subscribe, getVersion, getVersion);
}
function Seam({
  id,
  props,
  renderFailure
}) {
  const ctx = useWorkbench();
  useUIVersion();
  const { Component, Fallback, rev } = ctx.ui.resolveSeam(id);
  if (!Component) return renderFailure ? /* @__PURE__ */ jsx(Fragment, { children: renderFailure({ errorMessage: id, reset: () => location.reload() }) }) : null;
  const mergedProps = props ?? {};
  const safeDefault = Fallback && Fallback !== Component ? Fallback : null;
  const boundary = {
    ctx,
    pluginId: id,
    surface: `seam:${id}`,
    renderFallback: renderFailure ?? (() => null)
  };
  return /* @__PURE__ */ jsx(PluginViewErrorBoundary, { ...boundary, children: safeDefault ? /* @__PURE__ */ jsx(PluginViewErrorBoundary, { ...boundary, renderFallback: () => React.createElement(safeDefault, mergedProps), children: /* @__PURE__ */ jsx(Component, { ...mergedProps }) }) : /* @__PURE__ */ jsx(Component, { ...mergedProps }) }, `${id}:${rev}`);
}
function Slot({
  id,
  context
}) {
  const ctx = useWorkbench();
  useUIVersion();
  const items = ctx.ui.getSlotItems(id);
  if (items.length === 0) return null;
  return /* @__PURE__ */ jsx(Fragment, { children: items.map((item) => /* @__PURE__ */ jsx(
    SlotItemErrorBoundary,
    {
      ctx,
      slotId: id,
      itemId: item.id,
      owner: item.owner,
      children: () => item.render(context)
    },
    `${item.id}-${item.sn}`
  )) });
}
function useContributions(listId) {
  const ctx = useWorkbench();
  useUIVersion();
  return ctx.ui.getContributions(listId);
}
function useContributionOwners(listId) {
  const ctx = useWorkbench();
  useUIVersion();
  return ctx.ui.getContributionOwners(listId);
}
function useSlotCount(id) {
  const ctx = useWorkbench();
  useUIVersion();
  return ctx.ui.getSlotItems(id).length;
}
function useKernelPlugins() {
  const ctx = useWorkbench();
  const plugins = React.useMemo(() => ctx.plugins, [ctx]);
  const subscribe = React.useCallback((listener) => plugins.subscribe(listener), [plugins]);
  const getSnapshot = React.useCallback(() => plugins.kernelPlugins(), [plugins]);
  return React.useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
}
function useManagedPlugins() {
  const ctx = useWorkbench();
  const plugins = React.useMemo(() => ctx.plugins, [ctx]);
  const subscribe = React.useCallback((listener) => plugins.subscribe(listener), [plugins]);
  const getSnapshot = React.useCallback(() => plugins.getSnapshot(), [plugins]);
  return React.useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
}
export {
  PluginViewErrorBoundary,
  Seam,
  Slot,
  SlotItemErrorBoundary,
  UIService,
  WorkbenchProvider,
  latestById,
  useContributionOwners,
  useContributions,
  useKernelPlugins,
  useManagedPlugins,
  useOptionalWorkbench,
  useSlotCount,
  useUIVersion,
  useWorkbench
};
