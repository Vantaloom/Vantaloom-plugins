import type { WebSocketLike } from "./raw-stream-lane";
import type { TransportClock } from "./watchdog-clock";
export type WorkbenchConnectionPhase = "connecting" | "connected" | "reconnecting" | "disconnected";
export type TransportWireMode = "connect-v1" | "none";
export interface WorkbenchConnectionSnapshot {
    phase: WorkbenchConnectionPhase;
    connected: boolean;
    endpoint: string;
    wireMode: TransportWireMode;
    bootId: string | null;
    localNodeId: string;
    canonicalNodeId?: string;
    activeAccountKey?: string;
    attempt: number;
    nextRetryAtMs: number | null;
    latencyMs: number | null;
    lastConnectedAtMs: number | null;
    lastError: string | null;
    droppedFrames: number;
}
export interface WorkbenchTransportOptions {
    endpoint?: string;
    autoStart?: boolean;
    preferredWireMode?: "auto" | "connect-v1";
    enableMuxWs?: boolean;
    useBinaryConnect?: boolean;
    handshakeTimeoutMs?: number;
    watchdogIdleMs?: number;
    pingTimeoutMs?: number;
    sleepJumpThresholdMs?: number;
    disconnectAfterAttempts?: number;
    baseBackoffMs?: number;
    maxBackoffMs?: number;
    maxConcurrentLowerTierRpcs?: number;
    remoteTopicIdleGraceMs?: number;
    clock?: TransportClock;
    fetchImpl?: typeof globalThis.fetch;
    createWebSocket?: (url: string) => WebSocketLike;
}
