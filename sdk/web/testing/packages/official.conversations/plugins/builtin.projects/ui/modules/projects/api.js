import * as React from "react";
import { useManagedPlugins, useWorkbench } from "@vantaloom/workbench-kernel";
const PROJECTS_SERVICE = "projects";
import {
  EMPTY_TEMPLATE
} from "./contract";
const NO_PROJECTS = Object.freeze([]);
const subscribeNothing = () => () => {
};
function useProjectsService() {
  const ctx = useWorkbench();
  const plugins = useManagedPlugins();
  return React.useMemo(
    () => ctx.get(PROJECTS_SERVICE),
    // plugins 只当版本号用：插件启停后重取一次。
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [ctx, plugins]
  );
}
function useProjectList() {
  const service = useProjectsService();
  const subscribe = React.useCallback(
    (listener) => service ? service.subscribe(listener) : subscribeNothing(),
    [service]
  );
  const get = React.useCallback(() => service ? service.list() : NO_PROJECTS, [service]);
  return React.useSyncExternalStore(subscribe, get, get);
}
function useLiveProjectIds() {
  const projects = useProjectList();
  return React.useMemo(() => new Set(projects.map((p) => p.id)), [projects]);
}
export {
  EMPTY_TEMPLATE,
  PROJECTS_SERVICE,
  useLiveProjectIds,
  useProjectList,
  useProjectsService
};
