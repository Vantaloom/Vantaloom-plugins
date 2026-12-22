import { Context, Service } from "cordis";
import type { BootstrapPayload } from "./types";
import { WorkbenchTransport, type TopicDeliveryEvent, type WorkbenchConnectionPhase, type WorkbenchConnectionSnapshot, type WorkbenchTransportOptions } from "./transport/workbench-transport";
export interface BackendSnapshot {
    connected: boolean;
    phase: WorkbenchConnectionPhase;
    endpoint: string;
    latencyMs: number | null;
    lastError: string | null;
    data: BootstrapPayload;
}
declare module "cordis" {
    interface Events {
        "backend/account-switched"(nextAccountKey: string, previousAccountKey: string): void;
    }
}
export declare class BackendService extends Service {
    static provide: string;
    readonly nodeId: string;
    readonly transport: WorkbenchTransport;
    private data;
    private listeners;
    private cached;
    private readonly scopedViews;
    private trackedAccountKey;
    constructor(ctx: Context, endpointOrOptions?: string | WorkbenchTransportOptions);
    normalizeNodeId: (nodeId: string | undefined | null) => string;
    forNode: (nodeId: string) => BackendService;
    subscribe: (listener: () => void) => (() => void);
    subscribeConnection: (listener: () => void) => (() => void);
    getConnectionSnapshot: () => WorkbenchConnectionSnapshot;
    getTopic: <T>(topic: string, fallback: T) => T;
    subscribeTopic: <T = unknown>(topic: string, listener: (ev: TopicDeliveryEvent<T>) => void) => (() => void);
    private emit;
    refresh: () => Promise<void>;
    resyncIdentity: () => Promise<void>;
    getSnapshot: () => BackendSnapshot;
}
export declare function useBackendState(): BackendSnapshot;
export declare function useConnectionState(): WorkbenchConnectionSnapshot;
export declare function useBackendTopic<T>(topic: string, fallback: T): T;
