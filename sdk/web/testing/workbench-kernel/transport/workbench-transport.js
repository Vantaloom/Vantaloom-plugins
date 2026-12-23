import { Code, ConnectError, createClient } from "@connectrpc/connect";
import {
  QosTier
} from "@vantaloom/contracts";
import {
  executeDeclareWorkbenchPlugins,
  executePublishCommand,
  executeSetPluginEnabled
} from "./connect-wire-helper";
import { tellAll } from "../notify";
import { QosRpcScheduler, qosTierToRawPriority } from "./qos-rpc-scheduler";
import { RawStreamLane } from "./raw-stream-lane";
import { RemoteTopicMultiplexer } from "./remote-topic-multiplexer";
import { NODE_ID_HEADER } from "./rpc-header-routing";
import { createScopedWorkbenchTransport } from "./scoped-transport";
import { KERNEL_TOPICS, TopicSubscriptionBus } from "./topic-subscription-bus";
import { TransportConnectionEngine } from "./transport-connection-engine";
import { WatchdogClock } from "./watchdog-clock";
class WorkbenchTransport {
  endpoint;
  nodeId = "local";
  watchdog;
  topicBus = new TopicSubscriptionBus();
  remoteTopicMux;
  rpcScheduler;
  rawLane;
  engine;
  /** 按契约对象记，不按服务名：插件带的契约可能比工作台的新，共用一个客户端就没有它新加的方法。 */
  serviceClients = /* @__PURE__ */ new WeakMap();
  scopedTransports = /* @__PURE__ */ new Map();
  stateListeners = /* @__PURE__ */ new Set();
  snapshotCache = null;
  lastKnownAccountKey = "";
  onOnlineBound = () => {
    if (!this.engine.disposed && this.engine.phase !== "connected") {
      this.engine.attempt = 0;
      void this.reconnectNow("browser-online");
    }
  };
  onVisibilityBound = () => {
    if (!this.engine.disposed && typeof document !== "undefined" && document.visibilityState === "visible") {
      if (this.watchdog.checkSleepClockJump() || this.engine.phase === "disconnected") {
        this.engine.attempt = 0;
        void this.reconnectNow("window-visible");
      }
    }
  };
  constructor(options = {}) {
    this.endpoint = (options.endpoint ?? "http://127.0.0.1:8790").replace(/\/+$/, "");
    this.watchdog = new WatchdogClock({
      clock: options.clock,
      watchdogIdleMs: options.watchdogIdleMs ?? 35e3,
      sleepJumpThresholdMs: options.sleepJumpThresholdMs ?? 15e3
    });
    const fetchImpl = options.fetchImpl ?? ((input, init) => globalThis.fetch(input, init));
    const createWebSocketFn = options.createWebSocket !== void 0 ? options.createWebSocket : options.fetchImpl !== void 0 ? null : typeof globalThis.WebSocket !== "undefined" ? (url) => new globalThis.WebSocket(url) : null;
    const muxEnabled = options.enableMuxWs ?? (createWebSocketFn !== null && (options.createWebSocket !== void 0 || options.fetchImpl === void 0));
    this.rpcScheduler = new QosRpcScheduler(options.maxConcurrentLowerTierRpcs ?? 128);
    this.rawLane = new RawStreamLane({
      endpoint: this.endpoint,
      createWebSocket: createWebSocketFn,
      onActivity: () => this.watchdog.touchActivity(),
      onDroppedFrame: () => {
        this.engine.droppedFrames++;
        this.snapshotCache = null;
      }
    });
    this.remoteTopicMux = new RemoteTopicMultiplexer({
      getClock: () => this.watchdog.clock,
      isLiveConnect: () => !this.engine.disposed && this.engine.phase === "connected" && this.engine.wireMode === "connect-v1",
      getClient: () => this.engine.ensureConnectClient(),
      getHeartbeatIntervalMs: () => Math.max(2e3, Math.floor(this.watchdog.watchdogIdleMs / 3)),
      touchActivity: () => this.watchdog.touchActivity(),
      onMalformedFrame: () => {
        this.engine.droppedFrames++;
        this.snapshotCache = null;
      },
      idleGraceMs: options.remoteTopicIdleGraceMs
    });
    this.engine = new TransportConnectionEngine(
      {
        endpoint: this.endpoint,
        watchdog: this.watchdog,
        fetchImpl,
        createWebSocketFn,
        preferredWireMode: options.preferredWireMode ?? "auto",
        muxEnabled,
        useBinaryConnect: options.useBinaryConnect ?? false,
        handshakeTimeoutMs: options.handshakeTimeoutMs ?? 4500,
        pingTimeoutMs: options.pingTimeoutMs ?? 4e3,
        disconnectAfterAttempts: options.disconnectAfterAttempts ?? 3,
        baseBackoffMs: options.baseBackoffMs ?? 300,
        maxBackoffMs: options.maxBackoffMs ?? 8e3,
        topicBus: this.topicBus,
        remoteTopicMux: this.remoteTopicMux,
        rawLane: this.rawLane,
        onLocalNodeIdentity: (localNodeId, canonicalNodeId, activeAccountKey) => {
          if (this.lastKnownAccountKey !== "" && this.lastKnownAccountKey !== activeAccountKey) {
            this.scopedTransports.clear();
          }
          this.lastKnownAccountKey = activeAccountKey;
          if (localNodeId !== "local") this.scopedTransports.delete(localNodeId);
          if (canonicalNodeId) this.scopedTransports.delete(canonicalNodeId);
        },
        onStateChanged: () => this.emitState()
      },
      (id) => this.normalizeNodeId(id)
    );
    if (typeof window !== "undefined") {
      window.addEventListener("online", this.onOnlineBound);
      window.addEventListener("visibilitychange", this.onVisibilityBound);
    }
    if (options.autoStart ?? typeof window !== "undefined") {
      void this.start();
    }
  }
  getCanonicalNodeId() {
    return this.engine.canonicalNodeId || this.engine.localNodeId || "local";
  }
  normalizeNodeId(nodeId) {
    const clean = (nodeId ?? "").trim();
    if (clean === "" || clean === "local" || this.engine.localNodeId !== "" && clean === this.engine.localNodeId || this.engine.canonicalNodeId !== "" && clean === this.engine.canonicalNodeId) {
      return "local";
    }
    return clean;
  }
  forNode(nodeId) {
    const clean = this.normalizeNodeId(nodeId);
    if (clean === "local") return this;
    let scoped = this.scopedTransports.get(clean);
    if (!scoped) {
      scoped = createScopedWorkbenchTransport(
        {
          transport: this,
          resolveActiveRpcTransport: (sig) => this.engine.resolveActiveRpcTransport(sig),
          getRemoteTopicSnapshot: (n, topic, fallback) => this.remoteTopicMux.getTopicSnapshot(n, topic, fallback),
          publishRemoteLocalTopic: (n, topic, val) => this.remoteTopicMux.publishLocalTopic(n, topic, val),
          subscribeRemoteTopic: (n, topic, listener) => this.remoteTopicMux.subscribeTopic(n, topic, listener)
        },
        clean
      );
      this.scopedTransports.set(clean, scoped);
    }
    return scoped;
  }
  hasActiveRemoteTopicStream(nodeId) {
    const clean = this.normalizeNodeId(nodeId);
    if (clean === "local") return this.engine.hasActiveLocalTopicStream();
    return this.remoteTopicMux.hasActiveStream(clean);
  }
  subscribe = (listener) => {
    this.stateListeners.add(listener);
    return () => this.stateListeners.delete(listener);
  };
  getSnapshot = () => {
    if (!this.snapshotCache) {
      this.snapshotCache = {
        phase: this.engine.phase,
        connected: this.engine.phase === "connected",
        endpoint: this.endpoint,
        wireMode: this.engine.wireMode,
        bootId: this.engine.bootId,
        localNodeId: this.engine.localNodeId,
        canonicalNodeId: this.engine.canonicalNodeId || void 0,
        activeAccountKey: this.engine.activeAccountKey || void 0,
        attempt: this.engine.attempt,
        nextRetryAtMs: this.engine.nextRetryAtMs,
        latencyMs: this.engine.latencyMs,
        lastConnectedAtMs: this.engine.lastConnectedAtMs,
        lastError: this.engine.lastError,
        droppedFrames: this.engine.droppedFrames
      };
    }
    return this.snapshotCache;
  };
  getTopicSnapshot(topic, fallback) {
    return this.topicBus.getTopicSnapshot(topic, fallback);
  }
  subscribeTopic(topic, listener) {
    return this.topicBus.subscribeTopic(
      topic,
      listener,
      {
        carries: (name) => this.engine.carriesTopic(name),
        restart: () => {
          if (this.engine.phase === "connected") this.engine.restartConnectStream();
        }
      }
    );
  }
  publishLocalTopic(topic, value) {
    this.topicBus.publishLocalTopic(topic, value, this.engine.bootId);
  }
  scheduleRpc(qos, task, signal) {
    return this.rpcScheduler.schedule(qos, task, signal);
  }
  async publishCommand(params) {
    const qos = params.qos ?? QosTier.P1_CONTROL;
    const targetNode = this.normalizeNodeId(params.targetNodeId);
    return this.scheduleRpc(
      qos,
      (sig) => executePublishCommand({
        client: this.engine.ensureConnectClient(),
        clock: this.watchdog.clock,
        targetNode,
        qos,
        commandId: params.commandId,
        expectedRevision: params.expectedRevision,
        topic: params.topic,
        action: params.action,
        payload: params.payload,
        signal: sig
      }),
      params.signal
    );
  }
  onRawStream(streamId, handler) {
    return this.rawLane.onRawStream(streamId, handler);
  }
  sendRawFrame(streamId, payload, options) {
    return this.rawLane.sendRawFrame(streamId, payload, options);
  }
  async start() {
    if (this.engine.disposed) return;
    return this.engine.connectOnce();
  }
  async reconnectNow(reason = "manual") {
    return this.engine.reconnectNow(reason);
  }
  async resyncIdentity() {
    return this.engine.resyncIdentity();
  }
  dispose() {
    if (this.engine.disposed) return;
    this.engine.disposed = true;
    this.watchdog.clearRetryTimer();
    this.watchdog.clearWatchdog();
    this.engine.teardownActiveStreams();
    this.remoteTopicMux.dispose();
    this.rawLane.dispose();
    this.rpcScheduler.clear();
    this.scopedTransports.clear();
    if (typeof window !== "undefined") {
      window.removeEventListener("online", this.onOnlineBound);
      window.removeEventListener("visibilitychange", this.onVisibilityBound);
    }
  }
  runWatchdogCheckNow() {
    return this.engine.evaluateWatchdog();
  }
  client(service) {
    let existing = this.serviceClients.get(service);
    if (!existing) {
      existing = createClient(service, this.engine.ensureConnectTransport());
      this.serviceClients.set(service, existing);
    }
    return existing;
  }
  async setPluginEnabledRemote(pluginId, enabled, nodeId) {
    if (this.engine.phase !== "connected" || this.engine.wireMode !== "connect-v1") {
      throw new ConnectError(
        `Cannot update remote plugin "${pluginId}": transport is not connected via connect-v1 (phase=${this.engine.phase}, wireMode=${this.engine.wireMode})`,
        Code.Unavailable
      );
    }
    const targetNode = this.normalizeNodeId(nodeId);
    await this.scheduleRpc(
      QosTier.P1_CONTROL,
      (sig) => executeSetPluginEnabled({
        client: this.engine.ensureConnectClient(),
        clock: this.watchdog.clock,
        pluginId,
        enabled,
        targetNode,
        signal: sig
      })
    );
  }
  async declareWorkbenchPluginsRemote(plugins) {
    if (this.engine.phase !== "connected" || this.engine.wireMode !== "connect-v1") {
      throw new ConnectError(
        `Cannot declare workbench plugins: transport is not connected via connect-v1 (phase=${this.engine.phase}, wireMode=${this.engine.wireMode})`,
        Code.Unavailable
      );
    }
    return this.scheduleRpc(
      QosTier.P1_CONTROL,
      (sig) => executeDeclareWorkbenchPlugins({
        client: this.engine.ensureConnectClient(),
        plugins,
        signal: sig
      })
    );
  }
  emitState() {
    this.snapshotCache = null;
    tellAll(this.stateListeners, "the connection");
  }
}
export {
  KERNEL_TOPICS,
  NODE_ID_HEADER,
  WorkbenchTransport,
  qosTierToRawPriority
};
