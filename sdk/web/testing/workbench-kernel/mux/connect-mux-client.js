import {
  create,
  fromBinary,
  toBinary
} from "@bufbuild/protobuf";
import {
  Code,
  ConnectError
} from "@connectrpc/connect";
import { PriorityFrameQueue, RawQosPriority } from "@vantaloom/contracts";
import {
  decodeMuxErrorPayload,
  encodeMuxFrame,
  encodeMuxOpenPayload,
  extractRoutingHeaders,
  MUX_FLAG,
  MUX_HEADER_LEN,
  MUX_KIND,
  MUX_MAGIC
} from "./mux-protocol";
class ConnectMuxClient {
  ws = null;
  nextStreamId = 1;
  closed = false;
  outbound = new PriorityFrameQueue(8192);
  streams = /* @__PURE__ */ new Map();
  clock;
  onActivity;
  onClose;
  constructor(options) {
    this.clock = options.clock;
    this.onActivity = options.onActivity;
    this.onClose = options.onClose;
  }
  static async connect(options) {
    const client = new ConnectMuxClient({
      clock: options.clock,
      onActivity: options.onActivity,
      onClose: options.onClose
    });
    await client.open(options.wsUrl, options.createWebSocket, options.openTimeoutMs ?? 4500);
    return client;
  }
  get isOpen() {
    return !this.closed && this.ws !== null && this.ws.readyState === 1;
  }
  close(reason = "Client closed ConnectMux") {
    if (this.closed) return;
    this.closed = true;
    const ws = this.ws;
    this.ws = null;
    this.outbound.clear();
    const err = new ConnectError(reason, Code.Unavailable);
    for (const [, s] of this.streams) {
      s.onEnd(err);
    }
    this.streams.clear();
    if (ws) {
      ws.onopen = null;
      ws.onmessage = null;
      ws.onerror = null;
      ws.onclose = null;
      try {
        ws.close();
      } catch {
      }
    }
  }
  open(wsUrl, createWebSocket, timeoutMs) {
    return new Promise((resolve, reject) => {
      let settled = false;
      let ws;
      try {
        ws = createWebSocket(wsUrl);
      } catch (err) {
        reject(err);
        return;
      }
      ws.binaryType = "arraybuffer";
      this.ws = ws;
      const timer = this.clock.setTimeout(() => {
        if (settled) return;
        settled = true;
        this.close("ConnectMux WebSocket open timeout");
        reject(new Error("ConnectMux WebSocket handshake timed out"));
      }, timeoutMs);
      ws.onopen = () => {
        if (settled) return;
        settled = true;
        this.clock.clearTimeout(timer);
        this.onActivity?.();
        this.flushOutbound();
        resolve();
      };
      ws.onmessage = (ev) => {
        this.onActivity?.();
        const raw = ev.data instanceof ArrayBuffer ? new Uint8Array(ev.data) : ev.data instanceof Uint8Array ? ev.data : null;
        if (!raw) return;
        this.handleFrame(raw);
      };
      ws.onerror = () => {
        if (!settled) {
          settled = true;
          this.clock.clearTimeout(timer);
          this.ws = null;
          this.closed = true;
          try {
            ws.close();
          } catch {
          }
          reject(new Error("ConnectMux WebSocket upgrade failed"));
        }
      };
      ws.onclose = (ev) => {
        const reason = ev?.reason || `ConnectMux WebSocket closed (code=${ev?.code ?? 1006})`;
        if (!settled) {
          settled = true;
          this.clock.clearTimeout(timer);
          this.ws = null;
          this.closed = true;
          reject(new Error(reason));
          return;
        }
        const wasOpen = !this.closed;
        this.close(reason);
        if (wasOpen) {
          this.onClose?.(reason);
        }
      };
    });
  }
  allocStreamId() {
    const id = this.nextStreamId >>> 0;
    this.nextStreamId = this.nextStreamId + 1 >>> 0;
    if (this.nextStreamId === 0) {
      this.nextStreamId = 1;
    }
    return id;
  }
  enqueueFrame(priority, frame) {
    if (this.closed || !this.ws) {
      throw new ConnectError("ConnectMux socket is closed", Code.Unavailable);
    }
    if (!this.outbound.enqueue(priority, frame)) {
      throw new ConnectError("ConnectMux outbound queue full", Code.ResourceExhausted);
    }
    this.flushOutbound();
  }
  flushOutbound() {
    if (this.closed || !this.ws || this.ws.readyState !== 1) return;
    while (this.outbound.size > 0) {
      const frame = this.outbound.dequeue();
      if (!frame) break;
      try {
        this.ws.send(frame);
      } catch (err) {
        const msg = err instanceof Error ? err.message : "ConnectMux send failed";
        this.close(msg);
        this.onClose?.(msg);
        return;
      }
    }
  }
  sendCancel(streamId) {
    if (this.closed || !this.ws || this.ws.readyState !== 1) return;
    const frame = encodeMuxFrame(MUX_KIND.RPC_CANCEL, RawQosPriority.P0_INTERACTIVE, 0, streamId, 0);
    if (this.outbound.enqueue(RawQosPriority.P0_INTERACTIVE, frame)) {
      this.flushOutbound();
    }
  }
  handleFrame(raw) {
    if (raw.byteLength < MUX_HEADER_LEN || raw[0] !== MUX_MAGIC) return;
    const view = new DataView(raw.buffer, raw.byteOffset, raw.byteLength);
    const kind = raw[1];
    const flags = raw[3];
    const streamId = view.getUint32(4, false);
    const seq = view.getUint32(8, false);
    const payload = raw.subarray(MUX_HEADER_LEN);
    if (kind === MUX_KIND.PING) {
      const pong = encodeMuxFrame(MUX_KIND.PONG, RawQosPriority.P0_INTERACTIVE, 0, streamId, seq, payload);
      if (this.outbound.enqueue(RawQosPriority.P0_INTERACTIVE, pong)) {
        this.flushOutbound();
      }
      return;
    }
    const pending = this.streams.get(streamId);
    if (!pending) return;
    if (kind === MUX_KIND.RPC_MESSAGE) {
      pending.onMessage(payload);
      return;
    }
    if (kind === MUX_KIND.RPC_END) {
      this.streams.delete(streamId);
      if ((flags & MUX_FLAG.ERROR) !== 0) {
        const { code, message } = decodeMuxErrorPayload(payload);
        pending.onEnd(new ConnectError(message, code));
      } else {
        pending.onEnd(null);
      }
    }
  }
  async unary(method, signal, timeoutMs, header, input) {
    if (signal?.aborted) {
      throw new ConnectError("Request aborted", Code.Canceled);
    }
    if (!this.isOpen) {
      throw new ConnectError("ConnectMux transport not open", Code.Unavailable);
    }
    const reqMsg = create(method.input, input);
    const protoBytes = toBinary(method.input, reqMsg);
    const rpcPath = `/${method.parent.typeName}/${method.name}`;
    const { headers, priority } = extractRoutingHeaders(header, reqMsg);
    const streamId = this.allocStreamId();
    const openPayload = encodeMuxOpenPayload(rpcPath, headers, protoBytes);
    return new Promise((resolve, reject) => {
      let respBytes = null;
      let settled = false;
      let timer = null;
      const cleanup = () => {
        if (timer !== null) {
          this.clock.clearTimeout(timer);
          timer = null;
        }
        signal?.removeEventListener("abort", onAbort);
      };
      const onAbort = () => {
        if (settled) return;
        settled = true;
        this.streams.delete(streamId);
        cleanup();
        this.sendCancel(streamId);
        reject(new ConnectError("Request canceled", Code.Canceled));
      };
      signal?.addEventListener("abort", onAbort, { once: true });
      if (timeoutMs !== void 0 && timeoutMs > 0) {
        timer = this.clock.setTimeout(() => {
          if (settled) return;
          settled = true;
          this.streams.delete(streamId);
          cleanup();
          this.sendCancel(streamId);
          reject(new ConnectError("Request deadline exceeded", Code.DeadlineExceeded));
        }, timeoutMs);
      }
      this.streams.set(streamId, {
        onMessage: (bytes) => {
          const copy = new Uint8Array(bytes.byteLength);
          copy.set(bytes);
          respBytes = copy;
        },
        onEnd: (err) => {
          if (settled) return;
          settled = true;
          cleanup();
          if (err) {
            reject(err);
            return;
          }
          try {
            const decoded = respBytes ? fromBinary(method.output, respBytes) : create(method.output);
            resolve({
              stream: false,
              service: method.parent,
              method,
              header: new Headers(),
              trailer: new Headers(),
              message: decoded
            });
          } catch (decodeErr) {
            reject(
              new ConnectError(
                decodeErr instanceof Error ? decodeErr.message : "Failed to decode protobuf response",
                Code.Internal
              )
            );
          }
        }
      });
      try {
        this.enqueueFrame(
          priority,
          encodeMuxFrame(MUX_KIND.RPC_OPEN, priority, MUX_FLAG.UNARY, streamId, 0, openPayload)
        );
      } catch (err) {
        settled = true;
        this.streams.delete(streamId);
        cleanup();
        reject(err);
      }
    });
  }
  async stream(method, signal, timeoutMs, header, input) {
    if (signal?.aborted) {
      throw new ConnectError("Stream aborted", Code.Canceled);
    }
    if (!this.isOpen) {
      throw new ConnectError("ConnectMux transport not open", Code.Unavailable);
    }
    const rpcPath = `/${method.parent.typeName}/${method.name}`;
    if (method.methodKind === "client_streaming" || method.methodKind === "bidi_streaming") {
      throw new ConnectError(
        `ConnectMux does not support ${method.methodKind} RPC (${rpcPath})`,
        Code.Unimplemented
      );
    }
    let firstInit;
    let inputMessageCount = 0;
    for await (const item of input) {
      inputMessageCount += 1;
      if (inputMessageCount > 1) {
        throw new ConnectError(
          `ConnectMux client-streaming (>1 request frame) is not implemented (${rpcPath})`,
          Code.Unimplemented
        );
      }
      firstInit = item;
    }
    const reqMsg = create(method.input, firstInit);
    const protoBytes = toBinary(method.input, reqMsg);
    const { headers, priority } = extractRoutingHeaders(header, reqMsg);
    const streamId = this.allocStreamId();
    const openPayload = encodeMuxOpenPayload(rpcPath, headers, protoBytes);
    const queue = [];
    let ended = false;
    let streamErr = null;
    let wakeReader = null;
    let timer = null;
    const wake = () => {
      const fn = wakeReader;
      wakeReader = null;
      fn?.();
    };
    const clearTimer = () => {
      if (timer !== null) {
        this.clock.clearTimeout(timer);
        timer = null;
      }
    };
    const onAbort = () => {
      if (ended) return;
      ended = true;
      streamErr = new ConnectError("Stream canceled", Code.Canceled);
      this.streams.delete(streamId);
      clearTimer();
      this.sendCancel(streamId);
      wake();
    };
    signal?.addEventListener("abort", onAbort, { once: true });
    if (timeoutMs !== void 0 && timeoutMs > 0) {
      timer = this.clock.setTimeout(() => {
        if (ended) return;
        ended = true;
        streamErr = new ConnectError("Stream deadline exceeded", Code.DeadlineExceeded);
        this.streams.delete(streamId);
        clearTimer();
        this.sendCancel(streamId);
        wake();
      }, timeoutMs);
    }
    this.streams.set(streamId, {
      onMessage: (bytes) => {
        try {
          const copy = new Uint8Array(bytes.byteLength);
          copy.set(bytes);
          const msg = fromBinary(method.output, copy);
          queue.push(msg);
          wake();
        } catch (decodeErr) {
          ended = true;
          streamErr = new ConnectError(
            decodeErr instanceof Error ? decodeErr.message : "Malformed stream protobuf message",
            Code.Internal
          );
          this.streams.delete(streamId);
          clearTimer();
          this.sendCancel(streamId);
          wake();
        }
      },
      onEnd: (err) => {
        ended = true;
        streamErr = err;
        clearTimer();
        wake();
      }
    });
    try {
      this.enqueueFrame(
        priority,
        encodeMuxFrame(MUX_KIND.RPC_OPEN, priority, 0, streamId, 0, openPayload)
      );
    } catch (err) {
      this.streams.delete(streamId);
      clearTimer();
      signal?.removeEventListener("abort", onAbort);
      throw err;
    }
    const self = this;
    async function* messageGenerator() {
      try {
        while (true) {
          while (queue.length > 0) {
            yield queue.shift();
          }
          if (ended) {
            if (streamErr) throw streamErr;
            return;
          }
          await new Promise((r) => {
            wakeReader = r;
          });
        }
      } finally {
        signal?.removeEventListener("abort", onAbort);
        clearTimer();
        if (!ended) {
          ended = true;
          self.streams.delete(streamId);
          self.sendCancel(streamId);
        }
      }
    }
    return {
      stream: true,
      service: method.parent,
      method,
      header: new Headers(),
      trailer: new Headers(),
      message: messageGenerator()
    };
  }
}
export {
  ConnectMuxClient
};
