import * as React from "react";
import { useManagedPlugins, useWorkbench } from "@vantaloom/workbench-kernel";
const SESSION_FILES_SERVICE = "sessionFiles";
import { restoredPermissionMode } from "./permission";
function useSessionFiles() {
  const ctx = useWorkbench();
  const plugins = useManagedPlugins();
  return React.useMemo(() => ctx.sessionFiles, [ctx, plugins]);
}
function useComposerDraft(conversationId) {
  const service = useSessionFiles();
  const subscribe = React.useCallback((listener) => service.subscribe(listener), [service]);
  const get = React.useCallback(() => service.draft(conversationId), [service, conversationId]);
  const draft = React.useSyncExternalStore(subscribe, get, get);
  React.useEffect(() => {
    if (!draft) void service.loadDraft(conversationId);
  }, [draft, service, conversationId]);
  return draft;
}
export {
  SESSION_FILES_SERVICE,
  restoredPermissionMode,
  useComposerDraft,
  useSessionFiles
};
