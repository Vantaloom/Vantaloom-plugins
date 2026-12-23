import * as React from "react";
import { Service } from "cordis";
import { announce } from "./notify";
import {
  WorkbenchTransport
} from "./transport/workbench-transport";
import { useWorkbench } from "./ui-registry";
class BackendService extends Service {
  static provide = "backend";
  nodeId = "local";
  transport;
  scopedViews = /* @__PURE__ */ new Map();
  trackedAccountKey = null;
  constructor(ctx, endpointOrOptions) {
    super(ctx, "backend");
    const opts = typeof endpointOrOptions === "string" ? { endpoint: endpointOrOptions } : endpointOrOptions ?? {};
    this.transport = new WorkbenchTransport(opts);
    const unsubConn = this.transport.subscribe(() => {
      const nextAcct = this.transport.getSnapshot().activeAccountKey?.trim() || "";
      if (nextAcct === "") return;
      const prevAcct = this.trackedAccountKey;
      this.trackedAccountKey = nextAcct;
      if (prevAcct === null || prevAcct === nextAcct) return;
      this.scopedViews.clear();
      announce(this.ctx, "backend/account-switched", nextAcct, prevAcct);
    });
    this.ctx.effect(
      () => () => {
        unsubConn();
        this.scopedViews.clear();
        this.transport.dispose();
      },
      "backend.transport"
    );
  }
  normalizeNodeId = (nodeId) => {
    return this.transport.normalizeNodeId(nodeId);
  };
  forNode = (nodeId) => {
    const clean = this.transport.normalizeNodeId(nodeId);
    if (clean === "local") return this;
    let view = this.scopedViews.get(clean);
    if (!view) {
      view = createScopedBackendService(this, clean);
      this.scopedViews.set(clean, view);
    }
    return view;
  };
  subscribeConnection = (listener) => {
    return this.transport.subscribe(listener);
  };
  getConnectionSnapshot = () => {
    return this.transport.getSnapshot();
  };
  getTopic = (topic, fallback) => {
    return this.transport.getTopicSnapshot(topic, fallback);
  };
  subscribeTopic = (topic, listener) => {
    return this.transport.subscribeTopic(topic, listener);
  };
  refresh = async () => {
    await this.transport.reconnectNow("manual");
  };
  resyncIdentity = async () => {
    await this.transport.resyncIdentity();
  };
}
function createScopedBackendService(root, cleanNodeId) {
  const scopedTransport = root.transport.forNode(cleanNodeId);
  const view = {
    nodeId: cleanNodeId,
    transport: scopedTransport,
    normalizeNodeId: (id) => root.normalizeNodeId(id),
    forNode: (id) => root.forNode(id),
    subscribeConnection: root.subscribeConnection,
    getConnectionSnapshot: root.getConnectionSnapshot,
    getTopic: (topic, fallback) => scopedTransport.getTopicSnapshot(topic, fallback),
    subscribeTopic: (topic, listener) => scopedTransport.subscribeTopic(topic, listener),
    refresh: root.refresh,
    resyncIdentity: root.resyncIdentity
  };
  return view;
}
function useConnectionState() {
  const ctx = useWorkbench();
  const backend = React.useMemo(() => ctx.backend, [ctx]);
  const subscribe = React.useCallback(
    (listener) => backend.subscribeConnection(listener),
    [backend]
  );
  const getSnapshot = React.useCallback(() => backend.getConnectionSnapshot(), [backend]);
  return React.useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
}
function useBackendTopic(topic, fallback) {
  const ctx = useWorkbench();
  const backend = React.useMemo(() => ctx.backend, [ctx]);
  const subscribe = React.useCallback(
    (onStoreChange) => backend.subscribeTopic(topic, () => onStoreChange()),
    [backend, topic]
  );
  const getSnap = React.useCallback(() => backend.getTopic(topic, fallback), [backend, topic, fallback]);
  return React.useSyncExternalStore(subscribe, getSnap, getSnap);
}
export {
  BackendService,
  useBackendTopic,
  useConnectionState
};
