import type { Transport } from "@connectrpc/connect";
export declare const NODE_ID_HEADER = "X-Vantaloom-Node-Id";
/**
 * Applies L96 3-tier node routing header precedence:
 * 1. Explicit per-call `callOptions.headers["X-Vantaloom-Node-Id"]` wins.
 * 2. Else scoped transport's `scopedNodeId` (`!== "local"`) sets `X-Vantaloom-Node-Id: scopedNodeId`
 *    (overriding any `{ target: { nodeId: "local" } }` or `{ meta: { targetNodeId: "local" } }` in proto bodies).
 * 3. Else extract non-`"local"` `msg.target?.nodeId || msg.meta?.targetNodeId`.
 */
export declare function applyRpcRoutingHeaders(headerInit: HeadersInit | undefined, scopedNodeId: string, normalizeNodeId: (nodeId: string | undefined | null) => string, message: unknown): Headers;
export declare function createNodeScopedConnectTransport(options: {
    scopedNodeId: string;
    normalizeNodeId: (nodeId: string | undefined | null) => string;
    resolveActiveRpcTransport: (signal: AbortSignal | undefined) => Promise<Transport>;
}): Transport;
