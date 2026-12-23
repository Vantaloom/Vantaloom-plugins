import "cordis"
import { Context, Service } from "cordis";
import { WorkbenchTransport, type TopicDeliveryEvent, type WorkbenchConnectionSnapshot, type WorkbenchTransportOptions } from "./transport/workbench-transport";
declare module "cordis" {
    interface Events {
        "backend/account-switched"(nextAccountKey: string, previousAccountKey: string): void;
    }
}
export declare class BackendService extends Service {
    static provide: string;
    readonly nodeId: string;
    readonly transport: WorkbenchTransport;
    private readonly scopedViews;
    private trackedAccountKey;
    constructor(ctx: Context, endpointOrOptions?: string | WorkbenchTransportOptions);
    normalizeNodeId: (nodeId: string | undefined | null) => string;
    forNode: (nodeId: string) => BackendService;
    subscribeConnection: (listener: () => void) => (() => void);
    getConnectionSnapshot: () => WorkbenchConnectionSnapshot;
    getTopic: <T>(topic: string, fallback: T) => T;
    subscribeTopic: <T = unknown>(topic: string, listener: (ev: TopicDeliveryEvent<T>) => void) => (() => void);
    refresh: () => Promise<void>;
    resyncIdentity: () => Promise<void>;
}
export declare function useConnectionState(): WorkbenchConnectionSnapshot;
export declare function useBackendTopic<T>(topic: string, fallback: T): T;
