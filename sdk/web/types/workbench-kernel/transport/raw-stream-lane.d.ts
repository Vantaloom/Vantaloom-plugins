import { RawFrameType, RawQosPriority, type RawFrame } from "@vantaloom/contracts";
export interface WebSocketLike {
    binaryType: BinaryType;
    readonly readyState: number;
    onopen: ((ev: Event) => void) | null;
    onmessage: ((ev: MessageEvent) => void) | null;
    onerror: ((ev: Event) => void) | null;
    onclose: ((ev: CloseEvent) => void) | null;
    send(data: Uint8Array | ArrayBuffer): void;
    close(): void;
}
/**
 * Binary `RawStream` WebSocket fast-lane with 4-tier QoS outbound preemption.
 * Closes cleanly on stream teardown / `bootId` resets and reconnects on demand when active consumers exist.
 */
export declare class RawStreamLane {
    private readonly endpoint;
    private readonly createWebSocketFn;
    private readonly onActivity;
    private readonly onDroppedFrame;
    private rawWs;
    private rawWsPath;
    private disposed;
    private readonly rawDecoder;
    private readonly rawOutbound;
    private readonly rawStreamHandlers;
    constructor(options: {
        endpoint: string;
        createWebSocket: ((url: string) => WebSocketLike) | null;
        onActivity: () => void;
        onDroppedFrame: () => void;
    });
    setPath(path: string | null): void;
    hasActiveConsumers(): boolean;
    onRawStream(streamId: number, handler: (frame: RawFrame) => void): () => void;
    sendRawFrame(streamId: number, payload: Uint8Array, options?: {
        qos?: RawQosPriority;
        type?: RawFrameType;
        flags?: number;
        seqOrAck?: number;
    }): boolean;
    ensureConnected(): void;
    close(): void;
    dispose(): void;
    private flushOutbound;
}
