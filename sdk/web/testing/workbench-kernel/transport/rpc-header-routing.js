const NODE_ID_HEADER = "X-Vantaloom-Node-Id";
const QOS_HEADER = "X-Vantaloom-Qos-Tier";
const CMD_ID_HEADER = "X-Vantaloom-Command-Id";
function applyRpcRoutingHeaders(headerInit, scopedNodeId, normalizeNodeId, message) {
  const hdrs = new Headers(headerInit);
  const msg = message;
  if (!hdrs.has(NODE_ID_HEADER)) {
    const cleanScope = normalizeNodeId(scopedNodeId);
    if (cleanScope !== "local") {
      hdrs.set(NODE_ID_HEADER, cleanScope);
    } else {
      const candidate = normalizeNodeId(msg?.target?.nodeId || msg?.meta?.targetNodeId);
      if (candidate !== "local") {
        hdrs.set(NODE_ID_HEADER, candidate);
      }
    }
  }
  const qos = msg?.meta?.qos;
  if (qos && qos > 0 && !hdrs.has(QOS_HEADER)) {
    hdrs.set(QOS_HEADER, String(qos));
  }
  const cmdId = msg?.meta?.commandId;
  if (cmdId && !hdrs.has(CMD_ID_HEADER)) {
    hdrs.set(CMD_ID_HEADER, cmdId);
  }
  return hdrs;
}
function createNodeScopedConnectTransport(options) {
  const { scopedNodeId, normalizeNodeId, resolveActiveRpcTransport } = options;
  return {
    unary: async (method, signal, timeoutMs, header, input, contextValues) => {
      const hdrs = applyRpcRoutingHeaders(header, scopedNodeId, normalizeNodeId, input);
      const active = await resolveActiveRpcTransport(signal);
      return active.unary(method, signal, timeoutMs, hdrs, input, contextValues);
    },
    stream: async (method, signal, timeoutMs, header, input, contextValues) => {
      const active = await resolveActiveRpcTransport(signal);
      const initialHdrs = new Headers(header);
      const cleanScope = normalizeNodeId(scopedNodeId);
      if (initialHdrs.has(NODE_ID_HEADER) || cleanScope !== "local") {
        const hdrs = applyRpcRoutingHeaders(header, scopedNodeId, normalizeNodeId, void 0);
        return active.stream(method, signal, timeoutMs, hdrs, input, contextValues);
      }
      if (method.methodKind === "server_streaming") {
        const iterator = input[Symbol.asyncIterator]();
        const first = await iterator.next();
        const hdrs = applyRpcRoutingHeaders(
          header,
          scopedNodeId,
          normalizeNodeId,
          first.done ? void 0 : first.value
        );
        async function* replayInput() {
          if (!first.done) {
            yield first.value;
            while (true) {
              const next = await iterator.next();
              if (next.done) break;
              yield next.value;
            }
          }
        }
        return active.stream(method, signal, timeoutMs, hdrs, replayInput(), contextValues);
      }
      return active.stream(method, signal, timeoutMs, initialHdrs, input, contextValues);
    }
  };
}
export {
  NODE_ID_HEADER,
  applyRpcRoutingHeaders,
  createNodeScopedConnectTransport
};
