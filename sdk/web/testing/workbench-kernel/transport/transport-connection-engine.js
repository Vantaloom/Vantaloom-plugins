import { create } from "@bufbuild/protobuf";
import { Code, ConnectError, createClient } from "@connectrpc/connect";
import {
  HandshakeRequestSchema,
  KernelTransportService,
  SubscribeTopicsRequestSchema
} from "@vantaloom/contracts";
import {
  awaitMuxPromise,
  buildHttpConnectTransport,
  openMuxSocket,
  probeTransportLiveness,
  verifyConnectV1Health
} from "./connect-wire-helper";
import { createNodeScopedConnectTransport } from "./rpc-header-routing";
class TransportConnectionEngine {
  phase = "connecting";
  wireMode = "none";
  bootId = null;
  localNodeId = "local";
  canonicalNodeId = "";
  activeAccountKey = "";
  attempt = 0;
  nextRetryAtMs = null;
  latencyMs = null;
  lastConnectedAtMs = null;
  lastError = null;
  droppedFrames = 0;
  disposed = false;
  cfg;
  connectTransportInstance = null;
  httpConnectTransport = null;
  muxClient = null;
  muxOpeningPromise = null;
  connectClient = null;
  inflightConnect = null;
  streamAbort = null;
  streamTopics = /* @__PURE__ */ new Set();
  normalizeNodeId;
  constructor(cfg, normalizeNodeId) {
    this.cfg = cfg;
    this.normalizeNodeId = normalizeNodeId;
  }
  get clock() {
    return this.cfg.watchdog.clock;
  }
  hasActiveLocalTopicStream() {
    return this.streamAbort !== null && !this.streamAbort.signal.aborted;
  }
  carriesTopic(topic) {
    return this.hasActiveLocalTopicStream() && this.streamTopics.has(topic);
  }
  ensureConnectTransport() {
    if (!this.connectTransportInstance) {
      this.connectTransportInstance = createNodeScopedConnectTransport({
        scopedNodeId: "local",
        normalizeNodeId: this.normalizeNodeId,
        resolveActiveRpcTransport: (sig) => this.resolveActiveRpcTransport(sig)
      });
    }
    return this.connectTransportInstance;
  }
  ensureConnectClient() {
    if (!this.connectClient) {
      this.connectClient = createClient(KernelTransportService, this.ensureConnectTransport());
    }
    return this.connectClient;
  }
  async resolveActiveRpcTransport(signal) {
    if (this.disposed) {
      throw new ConnectError("WorkbenchTransport is disposed", Code.Unavailable);
    }
    if (!this.cfg.muxEnabled) {
      if (!this.httpConnectTransport) {
        this.httpConnectTransport = buildHttpConnectTransport({
          endpoint: this.cfg.endpoint,
          useBinaryConnect: this.cfg.useBinaryConnect,
          fetchImpl: this.cfg.fetchImpl
        });
      }
      return this.httpConnectTransport;
    }
    if (this.muxClient?.isOpen) return this.muxClient;
    const waitPromise = this.muxOpeningPromise ?? (this.cfg.createWebSocketFn && this.phase === "connecting" && this.attempt === 0 ? this.openMuxTransport() : null);
    if (waitPromise) {
      await awaitMuxPromise(waitPromise, signal);
      if (this.muxClient?.isOpen) return this.muxClient;
    }
    throw new ConnectError(
      `ConnectMux WebSocket (/v3/mux) is not connected (phase=${this.phase})`,
      Code.Unavailable
    );
  }
  connectOnce() {
    if (this.inflightConnect) return this.inflightConnect;
    const p = this.performConnect().finally(() => {
      if (this.inflightConnect === p) this.inflightConnect = null;
    });
    this.inflightConnect = p;
    return p;
  }
  async reconnectNow(reason = "manual") {
    if (this.disposed) return;
    this.cfg.watchdog.clearRetryTimer();
    this.teardownActiveStreams();
    if (reason === "manual") this.attempt = 0;
    if (this.phase === "connected" || this.phase === "disconnected") {
      this.setPhase("reconnecting", this.lastError);
    }
    return this.connectOnce();
  }
  async resyncIdentity() {
    if (this.disposed || this.phase !== "connected" || this.wireMode !== "connect-v1") return;
    const ctrl = new AbortController();
    const timer = this.clock.setTimeout(() => ctrl.abort(), this.cfg.handshakeTimeoutMs);
    try {
      const hs = await this.ensureConnectClient().handshake(
        create(HandshakeRequestSchema, {
          clientName: "vantaloom-workbench",
          clientVersion: "3.0.0-alpha.1",
          protocolVersion: 1,
          supportsRawStreamWs: Boolean(this.cfg.createWebSocketFn),
          previousBootId: this.bootId ?? ""
        }),
        { signal: ctrl.signal }
      );
      if (this.disposed) return;
      const nextAcct = hs.activeAccountKey || "local";
      const bootChanged = Boolean(hs.bootId && hs.bootId !== this.bootId);
      const acctChanged = this.activeAccountKey !== "" && this.activeAccountKey !== nextAcct;
      this.localNodeId = hs.localNodeId || "local";
      this.canonicalNodeId = hs.canonicalNodeId || "";
      this.activeAccountKey = nextAcct;
      this.cfg.onLocalNodeIdentity(this.localNodeId, this.canonicalNodeId, this.activeAccountKey);
      if (bootChanged && hs.bootId) {
        this.bootId = hs.bootId;
        this.handleKernelBootReset(hs.bootId);
        this.restartConnectStream();
      } else if (acctChanged && this.bootId) {
        this.handleKernelBootReset(this.bootId);
        this.restartConnectStream();
      }
      if (hs.plugins.length > 0) {
        this.cfg.topicBus.deliverPluginSummarySnapshot(hs.plugins, this.bootId);
      }
      this.cfg.onStateChanged();
    } catch {
    } finally {
      this.clock.clearTimeout(timer);
    }
  }
  restartConnectStream() {
    if (this.disposed || this.wireMode !== "connect-v1") return;
    this.streamAbort?.abort();
    const ctrl = new AbortController();
    this.streamAbort = ctrl;
    const subscriptions = this.cfg.topicBus.buildSubscriptions();
    this.streamTopics = new Set(subscriptions.map((s) => s.topic));
    const req = create(SubscribeTopicsRequestSchema, {
      bootId: this.bootId ?? "",
      subscriptions,
      heartbeatIntervalMs: Math.max(2e3, Math.floor(this.cfg.watchdog.watchdogIdleMs / 3))
    });
    const client = this.ensureConnectClient();
    void (async () => {
      try {
        for await (const frame of client.subscribeTopics(req, { signal: ctrl.signal })) {
          if (ctrl.signal.aborted || this.disposed) return;
          this.cfg.watchdog.touchActivity();
          this.cfg.topicBus.ingestConnectFrame(frame, this.bootId, {
            onBootIdChanged: (newBootId) => {
              this.handleLiveBootChange(newBootId);
            },
            onSeqGap: () => this.restartConnectStream(),
            onMalformedFrame: () => {
              this.droppedFrames++;
              this.cfg.onStateChanged();
            }
          });
        }
        if (!ctrl.signal.aborted && !this.disposed) {
          this.handleStreamDrop("Topic stream closed by server");
        }
      } catch (err) {
        if (!ctrl.signal.aborted && !this.disposed) {
          this.handleStreamDrop(err instanceof Error ? err.message : String(err));
        }
      }
    })();
  }
  async evaluateWatchdog() {
    if (this.disposed || this.phase !== "connected") return;
    if (this.cfg.watchdog.checkSleepClockJump()) {
      this.attempt = 0;
      await this.reconnectNow("sleep-clock-jump");
      return;
    }
    if (this.cfg.watchdog.idleDurationMs() >= this.cfg.watchdog.watchdogIdleMs) {
      const res = await probeTransportLiveness({
        client: this.ensureConnectClient(),
        clock: this.clock,
        pingTimeoutMs: this.cfg.pingTimeoutMs
      });
      if (this.disposed) return;
      if (!res.alive) {
        this.handleStreamDrop("Watchdog detected half-open dead connection");
        return;
      }
      if (res.bootId && this.bootId && res.bootId !== this.bootId) {
        this.handleLiveBootChange(res.bootId);
      }
      if (res.latencyMs !== void 0) {
        this.latencyMs = res.latencyMs;
        this.cfg.onStateChanged();
      }
      this.cfg.watchdog.touchActivity();
    }
    this.armWatchdog();
  }
  teardownActiveStreams() {
    if (this.streamAbort) {
      this.streamAbort.abort();
      this.streamAbort = null;
    }
    this.cfg.remoteTopicMux.teardownAllStreams();
    if (this.muxClient) {
      const mux = this.muxClient;
      this.muxClient = null;
      mux.close();
    }
    this.cfg.rawLane.close();
  }
  setPhase(phase, error = null) {
    const changed = this.phase !== phase || this.lastError !== error || phase === "connected" && this.nextRetryAtMs !== null;
    this.phase = phase;
    this.lastError = error;
    if (phase === "connected") {
      this.attempt = 0;
      this.nextRetryAtMs = null;
      this.lastConnectedAtMs = this.clock.wallNow();
    }
    if (changed) this.cfg.onStateChanged();
  }
  async performConnect() {
    if (this.disposed) return;
    this.cfg.watchdog.clearRetryTimer();
    if (this.lastConnectedAtMs !== null && this.phase === "connected") return;
    if (this.phase !== "reconnecting" && this.attempt > 0 && this.phase !== "disconnected") {
      this.setPhase("reconnecting", this.lastError);
    }
    const startMono = this.clock.monoNow();
    try {
      if (this.cfg.muxEnabled) {
        await this.openMuxTransport();
      } else {
        await verifyConnectV1Health({
          endpoint: this.cfg.endpoint,
          preferredWireMode: this.cfg.preferredWireMode,
          handshakeTimeoutMs: this.cfg.handshakeTimeoutMs,
          clock: this.clock,
          fetchImpl: this.cfg.fetchImpl
        });
      }
      if (!this.disposed) await this.establishConnectV1(startMono);
    } catch (err) {
      if (!this.disposed) {
        this.handleConnectFailure(err instanceof Error ? err.message : String(err));
      }
    }
  }
  openMuxTransport() {
    if (this.muxClient?.isOpen) return Promise.resolve(this.muxClient);
    if (this.muxOpeningPromise) return this.muxOpeningPromise;
    const p = openMuxSocket({
      endpoint: this.cfg.endpoint,
      createWebSocketFn: this.cfg.createWebSocketFn,
      clock: this.clock,
      handshakeTimeoutMs: this.cfg.handshakeTimeoutMs,
      isDisposed: () => this.disposed,
      onActivity: () => this.cfg.watchdog.touchActivity(),
      onClose: (reason) => {
        if (this.muxClient) {
          this.muxClient = null;
          this.handleStreamDrop(reason);
        }
      }
    }).then((mux) => {
      this.muxClient = mux;
      return mux;
    }).finally(() => {
      if (this.muxOpeningPromise === p) this.muxOpeningPromise = null;
    });
    this.muxOpeningPromise = p;
    return p;
  }
  async establishConnectV1(startMono) {
    const ctrl = new AbortController();
    const timer = this.clock.setTimeout(() => ctrl.abort(), this.cfg.handshakeTimeoutMs);
    let hs;
    try {
      hs = await this.ensureConnectClient().handshake(
        create(HandshakeRequestSchema, {
          clientName: "vantaloom-workbench",
          clientVersion: "3.0.0-alpha.1",
          protocolVersion: 1,
          supportsRawStreamWs: Boolean(this.cfg.createWebSocketFn),
          previousBootId: this.bootId ?? ""
        }),
        { signal: ctrl.signal }
      );
    } finally {
      this.clock.clearTimeout(timer);
    }
    if (this.disposed) return;
    const bootChanged = this.bootId !== null && hs.bootId !== "" && this.bootId !== hs.bootId;
    const nextAccountKey = hs.activeAccountKey || "local";
    const accountChanged = this.activeAccountKey !== "" && this.activeAccountKey !== nextAccountKey;
    this.bootId = hs.bootId || null;
    this.localNodeId = hs.localNodeId || "local";
    this.canonicalNodeId = hs.canonicalNodeId || "";
    this.activeAccountKey = nextAccountKey;
    this.cfg.onLocalNodeIdentity(this.localNodeId, this.canonicalNodeId, this.activeAccountKey);
    this.cfg.rawLane.setPath(hs.rawStreamWsPath || null);
    this.wireMode = "connect-v1";
    this.latencyMs = Math.max(0, Math.round(this.clock.monoNow() - startMono));
    this.cfg.watchdog.touchActivity();
    if (bootChanged || accountChanged) this.handleKernelBootReset(hs.bootId);
    if (hs.plugins.length > 0) {
      this.cfg.topicBus.deliverPluginSummarySnapshot(hs.plugins, this.bootId);
    }
    this.setPhase("connected", null);
    this.armWatchdog();
    this.restartConnectStream();
    this.cfg.remoteTopicMux.onLocalConnected();
    if (this.cfg.rawLane.hasActiveConsumers()) this.cfg.rawLane.ensureConnected();
  }
  handleKernelBootReset(newBootId) {
    this.cfg.rawLane.close();
    this.cfg.remoteTopicMux.teardownAllStreams();
    this.cfg.topicBus.resetForNewBoot(newBootId);
    if (this.phase === "connected" && this.cfg.rawLane.hasActiveConsumers()) {
      this.cfg.rawLane.ensureConnected();
    }
  }
  handleLiveBootChange(newBootId) {
    if (this.bootId === newBootId) return;
    this.bootId = newBootId;
    this.streamAbort?.abort();
    this.streamAbort = null;
    this.handleKernelBootReset(newBootId);
    this.cfg.onStateChanged();
    void (async () => {
      await this.refreshIdentityFromHandshake(newBootId);
      if (!this.disposed && this.bootId === newBootId) {
        this.restartConnectStream();
      }
    })();
  }
  async refreshIdentityFromHandshake(expectedBootId) {
    if (this.disposed) return;
    const ctrl = new AbortController();
    const timer = this.clock.setTimeout(() => ctrl.abort(), this.cfg.handshakeTimeoutMs);
    try {
      const hs = await this.ensureConnectClient().handshake(
        create(HandshakeRequestSchema, {
          clientName: "vantaloom-workbench",
          clientVersion: "3.0.0-alpha.1",
          protocolVersion: 1,
          supportsRawStreamWs: Boolean(this.cfg.createWebSocketFn),
          previousBootId: expectedBootId
        }),
        { signal: ctrl.signal }
      );
      if (this.disposed || hs.bootId && hs.bootId !== expectedBootId) return;
      this.localNodeId = hs.localNodeId || "local";
      this.canonicalNodeId = hs.canonicalNodeId || "";
      this.activeAccountKey = hs.activeAccountKey || "local";
      this.cfg.onLocalNodeIdentity(this.localNodeId, this.canonicalNodeId, this.activeAccountKey);
      if (hs.plugins.length > 0) {
        this.cfg.topicBus.deliverPluginSummarySnapshot(hs.plugins, this.bootId);
      }
      this.cfg.onStateChanged();
    } catch {
    } finally {
      this.clock.clearTimeout(timer);
    }
  }
  handleStreamDrop(reason) {
    if (this.disposed) return;
    this.cfg.watchdog.clearWatchdog();
    this.teardownActiveStreams();
    if (this.cfg.watchdog.checkSleepClockJump()) {
      this.attempt = 0;
      this.setPhase("reconnecting", "Resuming after system sleep");
      void this.connectOnce();
      return;
    }
    this.handleConnectFailure(reason);
  }
  handleConnectFailure(reason) {
    if (this.disposed) return;
    this.cfg.watchdog.clearWatchdog();
    this.teardownActiveStreams();
    this.attempt = this.cfg.watchdog.checkSleepClockJump() ? 0 : this.attempt + 1;
    const exp = Math.min(
      this.cfg.maxBackoffMs,
      this.cfg.baseBackoffMs * Math.pow(2, Math.max(0, this.attempt - 1))
    );
    const delayMs = Math.max(80, Math.round(exp * (0.5 + 0.5 * this.clock.random())));
    this.nextRetryAtMs = this.clock.wallNow() + delayMs;
    this.phase = this.attempt >= this.cfg.disconnectAfterAttempts ? "disconnected" : "reconnecting";
    this.lastError = reason;
    this.cfg.onStateChanged();
    this.cfg.watchdog.scheduleRetry(delayMs, () => void this.connectOnce());
  }
  armWatchdog() {
    this.cfg.watchdog.clearWatchdog();
    if (!this.disposed) {
      this.cfg.watchdog.armWatchdog(() => void this.evaluateWatchdog());
    }
  }
}
export {
  TransportConnectionEngine
};
