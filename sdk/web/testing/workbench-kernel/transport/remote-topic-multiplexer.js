import { create } from "@bufbuild/protobuf";
import {
  NodeTargetSchema,
  SubscribeTopicsRequestSchema
} from "@vantaloom/contracts";
import { NODE_ID_HEADER } from "./rpc-header-routing";
import {
  EMPTY_SUBSCRIBED_TOPICS,
  TopicSubscriptionBus
} from "./topic-subscription-bus";
const REMOTE_TOPIC_IDLE_GRACE_MS = 2e3;
class RemoteTopicMultiplexer {
  channels = /* @__PURE__ */ new Map();
  deps;
  disposed = false;
  constructor(deps) {
    this.deps = deps;
  }
  get idleGraceMs() {
    return this.deps.idleGraceMs ?? REMOTE_TOPIC_IDLE_GRACE_MS;
  }
  ensureChannel(nodeId) {
    let ch = this.channels.get(nodeId);
    if (!ch) {
      ch = {
        nodeId,
        bus: new TopicSubscriptionBus(EMPTY_SUBSCRIBED_TOPICS),
        bootId: null,
        subscriberCount: 0,
        streamAbort: null,
        sentTopics: /* @__PURE__ */ new Set(),
        openQueued: false,
        idleCloseTimer: null,
        retryTimer: null,
        retryAttempt: 0
      };
      this.channels.set(nodeId, ch);
    }
    return ch;
  }
  getTopicSnapshot(nodeId, topic, fallback) {
    const ch = this.channels.get(nodeId);
    return ch ? ch.bus.getTopicSnapshot(topic, fallback) : fallback;
  }
  publishLocalTopic(nodeId, topic, value) {
    const ch = this.ensureChannel(nodeId);
    ch.bus.publishLocalTopic(topic, value, ch.bootId);
  }
  subscribeTopic(nodeId, topic, listener) {
    const ch = this.ensureChannel(nodeId);
    ch.subscriberCount += 1;
    this.clearIdleTimer(ch);
    const unsub = ch.bus.subscribeTopic(
      topic,
      listener,
      {
        carries: (name) => ch.streamAbort !== null && ch.sentTopics.has(name),
        restart: () => this.scheduleStreamSync(ch)
      },
      () => {
        ch.subscriberCount = Math.max(0, ch.subscriberCount - 1);
        if (ch.subscriberCount === 0) {
          this.armIdleClose(ch);
        }
      }
    );
    return unsub;
  }
  onLocalConnected() {
    if (this.disposed) return;
    for (const ch of this.channels.values()) {
      if (ch.subscriberCount > 0) {
        ch.retryAttempt = 0;
        this.openOrRestartStream(ch);
      }
    }
  }
  teardownAllStreams() {
    for (const ch of this.channels.values()) {
      this.clearRetryTimer(ch);
      this.abortStream(ch);
    }
  }
  dispose() {
    if (this.disposed) return;
    this.disposed = true;
    for (const ch of this.channels.values()) {
      this.clearIdleTimer(ch);
      this.clearRetryTimer(ch);
      this.abortStream(ch);
    }
    this.channels.clear();
  }
  /** Exposed for unit tests inspecting active remote stream state. */
  hasActiveStream(nodeId) {
    const ch = this.channels.get(nodeId);
    return Boolean(ch && ch.streamAbort !== null && !ch.streamAbort.signal.aborted);
  }
  scheduleStreamSync(ch) {
    if (ch.openQueued || this.disposed) return;
    ch.openQueued = true;
    queueMicrotask(() => {
      ch.openQueued = false;
      if (this.disposed || !this.deps.isLiveConnect()) return;
      if (ch.subscriberCount === 0) return;
      const desired = ch.bus.activeTopicNames();
      if (desired.size === 0) return;
      if (ch.streamAbort !== null && [...desired].every((t) => ch.sentTopics.has(t))) {
        return;
      }
      this.openOrRestartStream(ch);
    });
  }
  armIdleClose(ch) {
    this.clearIdleTimer(ch);
    this.clearRetryTimer(ch);
    if (this.disposed) return;
    if (ch.streamAbort === null) return;
    ch.idleCloseTimer = this.deps.getClock().setTimeout(() => {
      ch.idleCloseTimer = null;
      if (ch.subscriberCount === 0) {
        this.abortStream(ch);
      }
    }, this.idleGraceMs);
  }
  clearIdleTimer(ch) {
    if (ch.idleCloseTimer !== null) {
      this.deps.getClock().clearTimeout(ch.idleCloseTimer);
      ch.idleCloseTimer = null;
    }
  }
  clearRetryTimer(ch) {
    if (ch.retryTimer !== null) {
      this.deps.getClock().clearTimeout(ch.retryTimer);
      ch.retryTimer = null;
    }
  }
  abortStream(ch) {
    if (ch.streamAbort) {
      ch.streamAbort.abort();
      ch.streamAbort = null;
    }
    ch.sentTopics.clear();
  }
  openOrRestartStream(ch) {
    if (this.disposed || !this.deps.isLiveConnect()) return;
    const subs = ch.bus.buildSubscriptions();
    if (subs.length === 0) {
      this.abortStream(ch);
      return;
    }
    this.clearRetryTimer(ch);
    this.abortStream(ch);
    const ctrl = new AbortController();
    ch.streamAbort = ctrl;
    ch.sentTopics = new Set(subs.map((s) => s.topic));
    const req = create(SubscribeTopicsRequestSchema, {
      bootId: ch.bootId ?? "",
      subscriptions: subs,
      heartbeatIntervalMs: this.deps.getHeartbeatIntervalMs(),
      target: create(NodeTargetSchema, { nodeId: ch.nodeId })
    });
    const client = this.deps.getClient();
    void (async () => {
      try {
        for await (const frame of client.subscribeTopics(req, {
          signal: ctrl.signal,
          headers: { [NODE_ID_HEADER]: ch.nodeId }
        })) {
          if (ctrl.signal.aborted || this.disposed) return;
          ch.retryAttempt = 0;
          this.deps.touchActivity();
          ch.bus.ingestConnectFrame(frame, ch.bootId, {
            onBootIdInitialized: (initialBootId) => {
              ch.bootId = initialBootId;
            },
            onBootIdChanged: (newBootId) => {
              ch.bootId = newBootId;
              ch.bus.resetForNewBoot(newBootId);
              this.openOrRestartStream(ch);
            },
            onSeqGap: () => {
              this.openOrRestartStream(ch);
            },
            onMalformedFrame: () => {
              this.deps.onMalformedFrame();
            }
          });
        }
        if (!ctrl.signal.aborted && !this.disposed) {
          this.scheduleRemoteRetry(ch);
        }
      } catch {
        if (ctrl.signal.aborted || this.disposed) return;
        this.scheduleRemoteRetry(ch);
      }
    })();
  }
  scheduleRemoteRetry(ch) {
    this.abortStream(ch);
    if (this.disposed || ch.subscriberCount === 0 || !this.deps.isLiveConnect()) return;
    ch.retryAttempt += 1;
    const base = this.deps.baseRetryMs ?? 500;
    const max = this.deps.maxRetryMs ?? 8e3;
    const exp = Math.min(max, base * Math.pow(2, Math.max(0, ch.retryAttempt - 1)));
    const delayMs = Math.max(100, Math.round(exp * (0.5 + 0.5 * this.deps.getClock().random())));
    this.clearRetryTimer(ch);
    ch.retryTimer = this.deps.getClock().setTimeout(() => {
      ch.retryTimer = null;
      if (!this.disposed && ch.subscriberCount > 0 && this.deps.isLiveConnect()) {
        this.openOrRestartStream(ch);
      }
    }, delayMs);
  }
}
export {
  REMOTE_TOPIC_IDLE_GRACE_MS,
  RemoteTopicMultiplexer
};
