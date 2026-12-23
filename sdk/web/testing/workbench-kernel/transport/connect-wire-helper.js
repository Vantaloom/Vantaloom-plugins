import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import {
  CommandMetaSchema,
  DeclareWorkbenchPluginsRequestSchema,
  PingRequestSchema,
  PluginCategory,
  PublishCommandRequestSchema,
  QosTier,
  SetPluginEnabledRequestSchema
} from "@vantaloom/contracts";
import { ConnectMuxClient } from "../mux/connect-mux-client";
import { createCommandId } from "./qos-rpc-scheduler";
import { NODE_ID_HEADER } from "./rpc-header-routing";
async function verifyConnectV1Health(options) {
  if (options.preferredWireMode === "connect-v1") return;
  const ctrl = new AbortController();
  const timer = options.clock.setTimeout(() => ctrl.abort(), options.handshakeTimeoutMs);
  try {
    const res = await options.fetchImpl(`${options.endpoint}/healthz`, {
      cache: "no-store",
      signal: ctrl.signal
    });
    if (!res.ok) {
      throw new Error(`Health check HTTP ${res.status}`);
    }
    const info = await res.json();
    if (info.protocol !== "connect-v1" && info.service !== "vantaloom-kernel") {
      throw new Error(
        `Unsupported backend protocol at /healthz: expected connect-v1, got ${info.protocol ?? info.service ?? "unknown"}`
      );
    }
  } finally {
    options.clock.clearTimeout(timer);
  }
}
function buildHttpConnectTransport(options) {
  return createConnectTransport({
    baseUrl: options.endpoint,
    useBinaryFormat: options.useBinaryConnect,
    fetch: options.fetchImpl
  });
}
function openMuxSocket(options) {
  if (!options.createWebSocketFn) {
    return Promise.reject(
      new ConnectError("ConnectMux WebSocket factory is unavailable", Code.Unavailable)
    );
  }
  const wsBase = options.endpoint.replace(/^http:/i, "ws:").replace(/^https:/i, "wss:");
  return ConnectMuxClient.connect({
    wsUrl: `${wsBase}/v3/mux`,
    createWebSocket: options.createWebSocketFn,
    clock: options.clock,
    openTimeoutMs: options.handshakeTimeoutMs,
    onActivity: options.onActivity,
    onClose: options.onClose
  }).then((mux) => {
    if (options.isDisposed()) {
      mux.close();
      throw new ConnectError("WorkbenchTransport is disposed", Code.Unavailable);
    }
    return mux;
  });
}
async function awaitMuxPromise(waitPromise, signal) {
  try {
    if (signal) {
      await Promise.race([
        waitPromise,
        new Promise((_, reject) => {
          const abortErr = () => reject(new ConnectError("Request aborted while awaiting ConnectMux", Code.Canceled));
          if (signal.aborted) abortErr();
          else signal.addEventListener("abort", abortErr, { once: true });
        })
      ]);
    } else {
      await waitPromise;
    }
  } catch (err) {
    if (err instanceof ConnectError) throw err;
    throw new ConnectError(
      `ConnectMux WebSocket (/v3/mux) unavailable: ${err instanceof Error ? err.message : String(err)}`,
      Code.Unavailable
    );
  }
}
async function executePublishCommand(options) {
  const cmdId = options.commandId ?? createCommandId();
  const bodyBytes = options.payload === void 0 ? new Uint8Array(0) : new TextEncoder().encode(JSON.stringify(options.payload));
  const req = create(PublishCommandRequestSchema, {
    meta: create(CommandMetaSchema, {
      commandId: cmdId,
      expectedRevision: options.expectedRevision ?? 0n,
      targetNodeId: options.targetNode,
      qos: options.qos,
      clientSentAtUnixMs: BigInt(options.clock.wallNow())
    }),
    topic: options.topic,
    action: options.action,
    contentType: "application/json",
    payload: bodyBytes
  });
  const res = await options.client.publishCommand(req, {
    signal: options.signal,
    headers: options.targetNode !== "local" ? { [NODE_ID_HEADER]: options.targetNode } : void 0
  });
  if (res.payload.byteLength === 0) {
    return void 0;
  }
  return JSON.parse(new TextDecoder().decode(res.payload));
}
async function executeSetPluginEnabled(options) {
  await options.client.setPluginEnabled(
    create(SetPluginEnabledRequestSchema, {
      meta: create(CommandMetaSchema, {
        commandId: createCommandId(),
        qos: QosTier.P1_CONTROL,
        targetNodeId: options.targetNode,
        clientSentAtUnixMs: BigInt(options.clock.wallNow())
      }),
      pluginId: options.pluginId,
      enabled: options.enabled
    }),
    {
      signal: options.signal,
      headers: options.targetNode !== "local" ? { [NODE_ID_HEADER]: options.targetNode } : void 0
    }
  );
}
async function executeDeclareWorkbenchPlugins(options) {
  const res = await options.client.declareWorkbenchPlugins(
    create(DeclareWorkbenchPluginsRequestSchema, {
      plugins: options.plugins.map((p) => ({
        pluginId: p.id,
        category: p.category === "core" ? PluginCategory.CORE : PluginCategory.BUILTIN,
        locked: p.locked,
        defaultEnabled: p.defaultEnabled
      }))
    }),
    { signal: options.signal }
  );
  return res.plugins;
}
async function probeTransportLiveness(options) {
  const ctrl = new AbortController();
  const timer = options.clock.setTimeout(() => ctrl.abort(), options.pingTimeoutMs);
  const t0 = options.clock.monoNow();
  try {
    const pong = await options.client.ping(
      create(PingRequestSchema, {
        clientMonotonicMs: BigInt(Math.round(t0)),
        clientWallUnixMs: BigInt(options.clock.wallNow())
      }),
      { signal: ctrl.signal }
    );
    return {
      alive: true,
      bootId: pong.bootId || void 0,
      latencyMs: Math.max(0, Math.round(options.clock.monoNow() - t0))
    };
  } catch {
    return { alive: false };
  } finally {
    options.clock.clearTimeout(timer);
  }
}
export {
  awaitMuxPromise,
  buildHttpConnectTransport,
  executeDeclareWorkbenchPlugins,
  executePublishCommand,
  executeSetPluginEnabled,
  openMuxSocket,
  probeTransportLiveness,
  verifyConnectV1Health
};
