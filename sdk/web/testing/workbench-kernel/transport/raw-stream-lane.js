import {
  PriorityFrameQueue,
  RawFrameFlags,
  RawFrameType,
  RawQosPriority,
  RawStreamDecoder,
  encodeRawFrame
} from "@vantaloom/contracts";
import { tellAll } from "../notify";
class RawStreamLane {
  endpoint;
  createWebSocketFn;
  onActivity;
  onDroppedFrame;
  rawWs = null;
  rawWsPath = null;
  disposed = false;
  rawDecoder = new RawStreamDecoder();
  rawOutbound = new PriorityFrameQueue(4096);
  rawStreamHandlers = /* @__PURE__ */ new Map();
  constructor(options) {
    this.endpoint = options.endpoint;
    this.createWebSocketFn = options.createWebSocket;
    this.onActivity = options.onActivity;
    this.onDroppedFrame = options.onDroppedFrame;
  }
  setPath(path) {
    if (this.rawWsPath !== path) {
      this.close();
      this.rawWsPath = path;
    }
  }
  hasActiveConsumers() {
    return this.rawStreamHandlers.size > 0 || this.rawOutbound.size > 0;
  }
  onRawStream(streamId, handler) {
    let set = this.rawStreamHandlers.get(streamId);
    if (!set) {
      set = /* @__PURE__ */ new Set();
      this.rawStreamHandlers.set(streamId, set);
    }
    set.add(handler);
    this.ensureConnected();
    return () => {
      const cur = this.rawStreamHandlers.get(streamId);
      if (!cur) return;
      cur.delete(handler);
      if (cur.size === 0) this.rawStreamHandlers.delete(streamId);
    };
  }
  sendRawFrame(streamId, payload, options) {
    const qos = options?.qos ?? RawQosPriority.P1_CONTROL;
    const frame = encodeRawFrame(
      {
        qos,
        type: options?.type ?? RawFrameType.DATA,
        flags: options?.flags ?? RawFrameFlags.NONE,
        streamId,
        seqOrAck: options?.seqOrAck ?? 0
      },
      payload
    );
    const ok = this.rawOutbound.enqueue(qos, frame);
    if (!ok) {
      this.onDroppedFrame();
      return false;
    }
    this.ensureConnected();
    this.flushOutbound();
    return true;
  }
  ensureConnected() {
    if (this.disposed || this.rawWs || !this.createWebSocketFn || !this.rawWsPath) return;
    const wsBase = this.endpoint.replace(/^http:/i, "ws:").replace(/^https:/i, "wss:");
    const path = this.rawWsPath.startsWith("/") ? this.rawWsPath : `/${this.rawWsPath}`;
    let ws;
    try {
      ws = this.createWebSocketFn(`${wsBase}${path}`);
    } catch {
      return;
    }
    ws.binaryType = "arraybuffer";
    this.rawWs = ws;
    this.rawDecoder.reset();
    ws.onopen = () => {
      this.flushOutbound();
    };
    ws.onmessage = (ev) => {
      this.onActivity();
      const bytes = ev.data instanceof ArrayBuffer ? new Uint8Array(ev.data) : ev.data instanceof Uint8Array ? ev.data : null;
      if (!bytes) return;
      try {
        this.rawDecoder.push(bytes, (frame) => {
          const handlers = this.rawStreamHandlers.get(frame.streamId);
          if (handlers) tellAll(handlers, `raw stream ${frame.streamId}`, frame);
        });
      } catch {
        this.onDroppedFrame();
        this.close();
      }
    };
    ws.onerror = () => {
      this.close();
    };
    ws.onclose = () => {
      if (this.rawWs === ws) {
        this.rawWs = null;
        this.rawDecoder.reset();
        if (!this.disposed && this.hasActiveConsumers()) {
        }
      }
    };
  }
  close() {
    if (!this.rawWs) return;
    const ws = this.rawWs;
    this.rawWs = null;
    this.rawDecoder.reset();
    ws.onopen = null;
    ws.onmessage = null;
    ws.onerror = null;
    ws.onclose = null;
    try {
      ws.close();
    } catch {
    }
  }
  dispose() {
    this.disposed = true;
    this.close();
    this.rawOutbound.clear();
  }
  flushOutbound() {
    if (!this.rawWs || this.rawWs.readyState !== 1) return;
    while (this.rawOutbound.size > 0) {
      const next = this.rawOutbound.dequeue();
      if (!next) break;
      try {
        this.rawWs.send(next);
      } catch {
        this.close();
        return;
      }
    }
  }
}
export {
  RawStreamLane
};
