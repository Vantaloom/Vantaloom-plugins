import * as React from "react";
import { useManagedPlugins, useWorkbench } from "@vantaloom/workbench-kernel";
import {
  baseNameOf,
  formatModified,
  formatSize,
  joinPath,
  parentPath,
  pathSegments
} from "../../files/path-helpers";
const MACHINE_FILES_SERVICE = "machineFiles";
function useMachineFiles() {
  const ctx = useWorkbench();
  const plugins = useManagedPlugins();
  return React.useMemo(() => ctx.machineFiles, [ctx, plugins]);
}
function useDirectory(machine, path) {
  const service = useMachineFiles();
  const subscribe = React.useCallback((listener) => service.subscribe(listener), [service]);
  const get = React.useCallback(() => service.list(machine, path), [service, machine, path]);
  return React.useSyncExternalStore(subscribe, get, get);
}
function useDirectoryLoading(machine, path) {
  const service = useMachineFiles();
  const subscribe = React.useCallback((listener) => service.subscribe(listener), [service]);
  const get = React.useCallback(() => service.isDirLoading?.(machine, path) ?? false, [service, machine, path]);
  return React.useSyncExternalStore(subscribe, get, get);
}
function useDirectoryError(machine, path) {
  const service = useMachineFiles();
  const subscribe = React.useCallback((listener) => service.subscribe(listener), [service]);
  const get = React.useCallback(() => service.dirError?.(machine, path), [service, machine, path]);
  return React.useSyncExternalStore(subscribe, get, get);
}
export {
  MACHINE_FILES_SERVICE,
  baseNameOf,
  formatModified,
  formatSize,
  joinPath,
  parentPath,
  pathSegments,
  useDirectory,
  useDirectoryError,
  useDirectoryLoading,
  useMachineFiles
};
