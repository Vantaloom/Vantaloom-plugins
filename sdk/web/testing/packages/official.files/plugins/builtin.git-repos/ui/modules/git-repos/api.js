import * as React from "react";
import { useManagedPlugins, useWorkbench } from "@vantaloom/workbench-kernel";
import { GIT_OPERATION_LABEL, GIT_STATUS_LETTER } from "../../repos/labels";
const GIT_REPOS_SERVICE = "gitRepos";
function useGitRepos() {
  const ctx = useWorkbench();
  const plugins = useManagedPlugins();
  return React.useMemo(() => ctx.gitRepos, [ctx, plugins]);
}
function useGitValue(select) {
  const service = useGitRepos();
  const subscribe = React.useCallback((listener) => service.subscribe(listener), [service]);
  const get = React.useCallback(() => select(service), [select, service]);
  return React.useSyncExternalStore(subscribe, get, get);
}
export {
  GIT_OPERATION_LABEL,
  GIT_REPOS_SERVICE,
  GIT_STATUS_LETTER,
  useGitRepos,
  useGitValue
};
