"use client";
import * as React from "react";
import { useManagedPlugins, useWorkbench } from "@vantaloom/workbench-kernel";
const DOWNLOADS_SERVICE = "downloads";
function useOptionalDownloads() {
  const ctx = useWorkbench();
  const plugins = useManagedPlugins();
  return React.useMemo(
    () => ctx.get(DOWNLOADS_SERVICE),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [ctx, plugins]
  );
}
const EMPTY_TASKS = Object.freeze([]);
const NOOP_UNSUB = () => () => {
};
function useDownloadsSnapshot(nodeId) {
  const svc = useOptionalDownloads();
  const subscribe = React.useCallback(
    (fn) => svc ? svc.subscribe(fn) : NOOP_UNSUB(),
    [svc]
  );
  const config = React.useSyncExternalStore(
    subscribe,
    () => svc ? svc.config(nodeId) : void 0,
    () => void 0
  );
  const tasks = React.useSyncExternalStore(
    subscribe,
    () => svc ? svc.tasks() : EMPTY_TASKS,
    () => EMPTY_TASKS
  );
  const pendingDraft = React.useSyncExternalStore(
    subscribe,
    () => svc ? svc.pendingDraft() : null,
    () => null
  );
  return { enabled: Boolean(svc), config, tasks, pendingDraft };
}
function useArtifactDownloadState(artifactKey) {
  const svc = useOptionalDownloads();
  const subscribe = React.useCallback(
    (fn) => svc ? svc.subscribe(fn) : NOOP_UNSUB(),
    [svc]
  );
  const draft = React.useSyncExternalStore(
    subscribe,
    () => svc ? svc.pendingDraft() : null,
    () => null
  );
  const task = React.useSyncExternalStore(
    subscribe,
    () => svc && artifactKey ? svc.taskForArtifact(artifactKey) : void 0,
    () => void 0
  );
  return {
    downloadsEnabled: Boolean(svc),
    isPendingConfirmation: Boolean(draft && draft.artifactKey === artifactKey),
    task
  };
}
export {
  DOWNLOADS_SERVICE,
  useArtifactDownloadState,
  useDownloadsSnapshot,
  useOptionalDownloads
};
