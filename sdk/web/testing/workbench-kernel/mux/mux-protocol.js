import { Code } from "@connectrpc/connect";
import { QosTier, RawQosPriority } from "@vantaloom/contracts";
const MUX_MAGIC = 86;
const MUX_HEADER_LEN = 12;
const MUX_KIND = {
  RPC_OPEN: 1,
  RPC_MESSAGE: 3,
  RPC_END: 4,
  RPC_CANCEL: 5,
  RAW_FRAME: 16,
  PING: 32,
  PONG: 33
};
const MUX_FLAG = {
  UNARY: 1 << 0,
  ERROR: 1 << 1
};
const TEXT_ENCODER = new TextEncoder();
const TEXT_DECODER = new TextDecoder();
function mapConnectCodeString(raw) {
  switch ((raw ?? "").toLowerCase()) {
    case "canceled":
    case "cancelled":
      return Code.Canceled;
    case "unknown":
      return Code.Unknown;
    case "invalid_argument":
      return Code.InvalidArgument;
    case "deadline_exceeded":
      return Code.DeadlineExceeded;
    case "not_found":
      return Code.NotFound;
    case "already_exists":
      return Code.AlreadyExists;
    case "permission_denied":
      return Code.PermissionDenied;
    case "resource_exhausted":
      return Code.ResourceExhausted;
    case "failed_precondition":
      return Code.FailedPrecondition;
    case "aborted":
      return Code.Aborted;
    case "out_of_range":
      return Code.OutOfRange;
    case "unimplemented":
      return Code.Unimplemented;
    case "internal":
      return Code.Internal;
    case "unavailable":
      return Code.Unavailable;
    case "data_loss":
      return Code.DataLoss;
    case "unauthenticated":
      return Code.Unauthenticated;
    default:
      return Code.Internal;
  }
}
function qosNumberToPriority(qosProtoEnum) {
  switch (qosProtoEnum) {
    case QosTier.P0_INTERACTIVE:
      return RawQosPriority.P0_INTERACTIVE;
    case QosTier.P1_CONTROL:
      return RawQosPriority.P1_CONTROL;
    case QosTier.P2_THROUGHPUT:
      return RawQosPriority.P2_THROUGHPUT;
    case QosTier.P3_BULK:
      return RawQosPriority.P3_BULK;
    default:
      return RawQosPriority.P1_CONTROL;
  }
}
function extractRoutingHeaders(headerInit, msg) {
  const hdrs = new Headers(headerInit);
  const typed = msg;
  const targetNode = (typed?.target?.nodeId || typed?.meta?.targetNodeId || "").trim();
  if (targetNode && targetNode !== "local" && !hdrs.has("X-Vantaloom-Node-Id")) {
    hdrs.set("X-Vantaloom-Node-Id", targetNode);
  }
  const qos = typed?.meta?.qos;
  if (qos && qos > 0 && !hdrs.has("X-Vantaloom-Qos-Tier")) {
    hdrs.set("X-Vantaloom-Qos-Tier", String(qos));
  }
  const cmdId = typed?.meta?.commandId;
  if (cmdId && !hdrs.has("X-Vantaloom-Command-Id")) {
    hdrs.set("X-Vantaloom-Command-Id", cmdId);
  }
  let priority = qosNumberToPriority(qos);
  if (!qos && hdrs.has("X-Vantaloom-Qos-Tier")) {
    const parsed = Number(hdrs.get("X-Vantaloom-Qos-Tier"));
    if (Number.isFinite(parsed)) {
      priority = qosNumberToPriority(parsed);
    }
  }
  const out = {};
  hdrs.forEach((v, k) => {
    out[k] = v;
  });
  return { headers: out, priority };
}
function encodeMuxFrame(kind, priority, flags, streamId, seq, payload) {
  const bodyLen = payload ? payload.byteLength : 0;
  const buf = new Uint8Array(MUX_HEADER_LEN + bodyLen);
  const view = new DataView(buf.buffer, buf.byteOffset, buf.byteLength);
  buf[0] = MUX_MAGIC;
  buf[1] = kind & 255;
  buf[2] = priority & 3;
  buf[3] = flags & 255;
  view.setUint32(4, streamId >>> 0, false);
  view.setUint32(8, seq >>> 0, false);
  if (payload && bodyLen > 0) {
    buf.set(payload, MUX_HEADER_LEN);
  }
  return buf;
}
function encodeMuxOpenPayload(rpcPath, headers, protoBytes) {
  const pathBytes = TEXT_ENCODER.encode(rpcPath);
  const headerKeys = Object.keys(headers);
  const hdrBytes = headerKeys.length > 0 ? TEXT_ENCODER.encode(JSON.stringify(headers)) : new Uint8Array(0);
  const out = new Uint8Array(2 + pathBytes.byteLength + 2 + hdrBytes.byteLength + protoBytes.byteLength);
  const view = new DataView(out.buffer, out.byteOffset, out.byteLength);
  view.setUint16(0, pathBytes.byteLength, false);
  out.set(pathBytes, 2);
  const hdrOff = 2 + pathBytes.byteLength;
  view.setUint16(hdrOff, hdrBytes.byteLength, false);
  if (hdrBytes.byteLength > 0) {
    out.set(hdrBytes, hdrOff + 2);
  }
  if (protoBytes.byteLength > 0) {
    out.set(protoBytes, hdrOff + 2 + hdrBytes.byteLength);
  }
  return out;
}
function decodeMuxErrorPayload(payload) {
  let code = Code.Internal;
  let message = "Mux RPC failed";
  if (payload.byteLength > 0) {
    try {
      const parsed = JSON.parse(TEXT_DECODER.decode(payload));
      code = mapConnectCodeString(parsed.code);
      if (parsed.message) message = parsed.message;
    } catch {
      message = TEXT_DECODER.decode(payload);
    }
  }
  return { code, message };
}
export {
  MUX_FLAG,
  MUX_HEADER_LEN,
  MUX_KIND,
  MUX_MAGIC,
  decodeMuxErrorPayload,
  encodeMuxFrame,
  encodeMuxOpenPayload,
  extractRoutingHeaders,
  mapConnectCodeString,
  qosNumberToPriority
};
