import { create } from "@bufbuild/protobuf";
import {
  DeltaOp,
  TopicDeliveryKind,
  TopicSubscriptionSchema
} from "@vantaloom/contracts";
import { tell, tellAll } from "../notify";
const KERNEL_TOPICS = {
  plugins: "kernel.plugins",
  updateActivity: "kernel.update-activity"
};
const DEFAULT_SUBSCRIBED_TOPICS = /* @__PURE__ */ new Set([KERNEL_TOPICS.plugins]);
const EMPTY_SUBSCRIBED_TOPICS = /* @__PURE__ */ new Set();
function mapDeltaOp(op) {
  switch (op) {
    case DeltaOp.PATCH:
      return "patch";
    case DeltaOp.REMOVE:
      return "remove";
    case DeltaOp.RESET:
      return "reset";
    default:
      return "upsert";
  }
}
class TopicSubscriptionBus {
  defaultTopics;
  topicValues = /* @__PURE__ */ new Map();
  topicSeqs = /* @__PURE__ */ new Map();
  topicListeners = /* @__PURE__ */ new Map();
  restartStreamQueued = false;
  constructor(defaultTopics = DEFAULT_SUBSCRIBED_TOPICS) {
    this.defaultTopics = defaultTopics;
  }
  getTopicSnapshot(topic, fallback) {
    return this.topicValues.has(topic) ? this.topicValues.get(topic) : fallback;
  }
  hasTopicSnapshot(topic) {
    return this.topicValues.has(topic);
  }
  activeTopicNames() {
    return /* @__PURE__ */ new Set([...this.defaultTopics, ...this.topicListeners.keys()]);
  }
  subscribeTopic(topic, listener, stream, onUnsubscribed) {
    let set = this.topicListeners.get(topic);
    if (!set) {
      set = /* @__PURE__ */ new Set();
      this.topicListeners.set(topic, set);
    }
    set.add(listener);
    let active = true;
    if (stream.carries(topic)) {
      queueMicrotask(() => {
        if (!active || !this.topicValues.has(topic)) return;
        tell(listener, `topic "${topic}"`, {
          topic,
          kind: "snapshot",
          seq: this.topicSeqs.get(topic) ?? 0n,
          bootId: null,
          data: this.topicValues.get(topic)
        });
      });
    } else {
      this.topicSeqs.delete(topic);
      if (!this.restartStreamQueued) {
        this.restartStreamQueued = true;
        queueMicrotask(() => {
          this.restartStreamQueued = false;
          stream.restart();
        });
      }
    }
    return () => {
      if (!active) return;
      active = false;
      const cur = this.topicListeners.get(topic);
      if (cur) {
        cur.delete(listener);
        if (cur.size === 0) {
          this.topicListeners.delete(topic);
        }
      }
      onUnsubscribed?.();
    };
  }
  publishLocalTopic(topic, value, bootId) {
    this.topicValues.set(topic, value);
    this.notifyTopic(topic, {
      topic,
      kind: "snapshot",
      seq: this.topicSeqs.get(topic) ?? 0n,
      bootId,
      data: value
    });
  }
  deliverPluginSummarySnapshot(plugins, bootId) {
    this.topicValues.set(KERNEL_TOPICS.plugins, plugins);
    this.notifyTopic(KERNEL_TOPICS.plugins, {
      topic: KERNEL_TOPICS.plugins,
      kind: "snapshot",
      seq: this.topicSeqs.get(KERNEL_TOPICS.plugins) ?? 0n,
      bootId,
      data: plugins
    });
  }
  resetForNewBoot(newBootId) {
    this.topicSeqs.clear();
    this.topicValues.clear();
    for (const [topic] of this.topicListeners) {
      this.notifyTopic(topic, {
        topic,
        kind: "reset",
        seq: 0n,
        bootId: newBootId,
        data: void 0
      });
    }
  }
  buildSubscriptions() {
    const topics = this.activeTopicNames();
    return [...topics].map(
      (topic) => create(TopicSubscriptionSchema, {
        topic,
        resumeFromSeq: this.topicSeqs.get(topic) ?? 0n
      })
    );
  }
  ingestConnectFrame(frame, currentBootId, callbacks) {
    if (frame.bootId) {
      if (!currentBootId) {
        callbacks.onBootIdInitialized?.(frame.bootId);
        currentBootId = frame.bootId;
      } else if (frame.bootId !== currentBootId) {
        callbacks.onBootIdChanged(frame.bootId);
        return;
      }
    }
    if (frame.kind === TopicDeliveryKind.HEARTBEAT) {
      return;
    }
    const topic = frame.topic;
    const prevSeq = this.topicSeqs.get(topic) ?? 0n;
    if (frame.kind === TopicDeliveryKind.DELTA && prevSeq > 0n) {
      if (frame.seq <= prevSeq) {
        return;
      }
      if (frame.seq > prevSeq + 1n) {
        this.topicSeqs.set(topic, 0n);
        callbacks.onSeqGap();
        return;
      }
    }
    let decoded = void 0;
    if (frame.payload.byteLength > 0) {
      try {
        const text = new TextDecoder().decode(frame.payload);
        decoded = !frame.contentType || frame.contentType.includes("json") ? JSON.parse(text) : text;
      } catch {
        callbacks.onMalformedFrame();
        return;
      }
    }
    if (frame.seq > 0n) {
      this.topicSeqs.set(topic, frame.seq);
    }
    const kind = frame.kind === TopicDeliveryKind.RESET ? "reset" : frame.kind === TopicDeliveryKind.DELTA ? "delta" : "snapshot";
    if (kind === "snapshot" || kind === "reset") {
      this.topicValues.set(topic, decoded);
    }
    this.notifyTopic(topic, {
      topic,
      kind,
      seq: frame.seq,
      bootId: currentBootId,
      nodeId: frame.nodeId || void 0,
      delta: frame.delta ? {
        op: mapDeltaOp(frame.delta.op),
        entityId: frame.delta.entityId,
        entityRevision: frame.delta.entityRevision
      } : void 0,
      data: decoded
    });
  }
  notifyTopic(topic, event) {
    const subs = this.topicListeners.get(topic);
    if (subs) tellAll(subs, `topic "${topic}"`, event);
  }
}
export {
  DEFAULT_SUBSCRIBED_TOPICS,
  EMPTY_SUBSCRIBED_TOPICS,
  KERNEL_TOPICS,
  TopicSubscriptionBus
};
