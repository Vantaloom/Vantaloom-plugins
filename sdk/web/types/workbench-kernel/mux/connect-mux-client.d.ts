import { type DescMessage, type DescMethodStreaming, type DescMethodUnary, type MessageInitShape } from "@bufbuild/protobuf";
import { type StreamResponse, type Transport, type UnaryResponse } from "@connectrpc/connect";
import type { WebSocketLike } from "../transport/raw-stream-lane";
import type { TransportClock } from "../transport/watchdog-clock";
export interface ConnectMuxClientOptions {
    wsUrl: string;
    createWebSocket: (url: string) => WebSocketLike;
    clock: TransportClock;
    openTimeoutMs?: number;
    onActivity?: () => void;
    onClose?: (reason: string) => void;
}
/**
 * `ConnectMuxClient` implements `@connectrpc/connect`'s `Transport` over ONE binary WebSocket (`/v3/mux`).
 */
export declare class ConnectMuxClient implements Transport {
    private ws;
    private nextStreamId;
    private closed;
    private readonly outbound;
    private readonly streams;
    private readonly clock;
    private readonly onActivity?;
    private readonly onClose?;
    private constructor();
    static connect(options: ConnectMuxClientOptions): Promise<ConnectMuxClient>;
    get isOpen(): boolean;
    close(reason?: string): void;
    private open;
    private allocStreamId;
    private enqueueFrame;
    private flushOutbound;
    private sendCancel;
    private handleFrame;
    unary<I extends DescMessage, O extends DescMessage>(method: DescMethodUnary<I, O>, signal: AbortSignal | undefined, timeoutMs: number | undefined, header: HeadersInit | undefined, input: MessageInitShape<I>): Promise<UnaryResponse<I, O>>;
    stream<I extends DescMessage, O extends DescMessage>(method: DescMethodStreaming<I, O>, signal: AbortSignal | undefined, timeoutMs: number | undefined, header: HeadersInit | undefined, input: AsyncIterable<MessageInitShape<I>>): Promise<StreamResponse<I, O>>;
}
