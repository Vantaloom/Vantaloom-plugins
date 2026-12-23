import { createClient } from "@connectrpc/connect";
import { createNodeScopedConnectTransport } from "./rpc-header-routing";
function createScopedWorkbenchTransport(adapter, cleanNodeId) {
  const root = adapter.transport;
  const serviceClients = /* @__PURE__ */ new WeakMap();
  const connectTransport = createNodeScopedConnectTransport({
    scopedNodeId: cleanNodeId,
    normalizeNodeId: (id) => root.normalizeNodeId(id),
    resolveActiveRpcTransport: (sig) => adapter.resolveActiveRpcTransport(sig)
  });
  const resolveEffectiveNode = () => root.normalizeNodeId(cleanNodeId);
  const view = {
    endpoint: root.endpoint,
    nodeId: cleanNodeId,
    normalizeNodeId: (id) => root.normalizeNodeId(id),
    getCanonicalNodeId: () => root.getCanonicalNodeId(),
    forNode: (id) => root.forNode(id),
    subscribe: root.subscribe,
    getSnapshot: root.getSnapshot,
    getTopicSnapshot(topic, fallback) {
      const target = resolveEffectiveNode();
      if (target === "local") return root.getTopicSnapshot(topic, fallback);
      return adapter.getRemoteTopicSnapshot(target, topic, fallback);
    },
    subscribeTopic(topic, listener) {
      const target = resolveEffectiveNode();
      if (target === "local") return root.subscribeTopic(topic, listener);
      return adapter.subscribeRemoteTopic(target, topic, listener);
    },
    publishLocalTopic(topic, value) {
      const target = resolveEffectiveNode();
      if (target === "local") {
        root.publishLocalTopic(topic, value);
        return;
      }
      adapter.publishRemoteLocalTopic(target, topic, value);
    },
    scheduleRpc(qos, task, signal) {
      return root.scheduleRpc(qos, task, signal);
    },
    publishCommand(params) {
      return root.publishCommand({
        ...params,
        targetNodeId: params.targetNodeId ?? resolveEffectiveNode()
      });
    },
    onRawStream(streamId, handler) {
      return root.onRawStream(streamId, handler);
    },
    sendRawFrame(streamId, payload, options) {
      return root.sendRawFrame(streamId, payload, options);
    },
    start: () => root.start(),
    reconnectNow: (reason) => root.reconnectNow(reason),
    dispose: () => {
    },
    runWatchdogCheckNow: () => root.runWatchdogCheckNow(),
    client(service) {
      if (resolveEffectiveNode() === "local") {
        return root.client(service);
      }
      let existing = serviceClients.get(service);
      if (!existing) {
        existing = createClient(service, connectTransport);
        serviceClients.set(service, existing);
      }
      return existing;
    },
    setPluginEnabledRemote(pluginId, enabled, nodeId) {
      return root.setPluginEnabledRemote(pluginId, enabled, nodeId ?? resolveEffectiveNode());
    },
    declareWorkbenchPluginsRemote(plugins) {
      return root.declareWorkbenchPluginsRemote(plugins);
    },
    hasActiveRemoteTopicStream(nodeId) {
      return root.hasActiveRemoteTopicStream(nodeId);
    }
  };
  return view;
}
export {
  createScopedWorkbenchTransport
};
