import { DeltaOp, TopicDeliveryKind, type PluginStateSummary, type TopicSubscription } from "@vantaloom/contracts";
export declare const KERNEL_TOPICS: {
    readonly plugins: "kernel.plugins";
    readonly fleet: "loomnet.fleet";
    readonly hubProblems: "topbar.hub-problems";
    readonly selfUpdate: "topbar.self-update";
    readonly updateActivity: "kernel.update-activity";
    readonly bootstrapRaw: "legacy.bootstrap";
};
export interface TopicDeliveryEvent<T = unknown> {
    topic: string;
    kind: "snapshot" | "delta" | "reset";
    seq: bigint;
    bootId: string | null;
    nodeId?: string;
    delta?: {
        op: "upsert" | "patch" | "remove" | "reset";
        entityId: string;
        entityRevision: bigint;
    };
    data: T;
}
export declare const DEFAULT_SUBSCRIBED_TOPICS: ReadonlySet<string>;
export declare const EMPTY_SUBSCRIBED_TOPICS: ReadonlySet<string>;
/** The stream that brings the topics in, as a subscriber needs to know it. */
export interface TopicStream {
    /** Whether the open stream already follows the topic, so that the value at hand is the current one. */
    carries(topic: string): boolean;
    /** Open the stream again with the topics now wanted; does nothing without a connection. */
    restart(): void;
}
/**
 * Multi-topic cursor (`seq`) bus with `bootId` restart reset & out-of-order/gap recovery.
 */
export declare class TopicSubscriptionBus {
    private readonly defaultTopics;
    private readonly topicValues;
    private readonly topicSeqs;
    private readonly topicListeners;
    private restartStreamQueued;
    constructor(defaultTopics?: ReadonlySet<string>);
    getTopicSnapshot<T>(topic: string, fallback: T): T;
    hasTopicSnapshot(topic: string): boolean;
    activeTopicNames(): Set<string>;
    subscribeTopic<T = unknown>(topic: string, listener: (ev: TopicDeliveryEvent<T>) => void, stream: TopicStream, onUnsubscribed?: () => void): () => void;
    publishLocalTopic<T>(topic: string, value: T, bootId: string | null): void;
    deliverPluginSummarySnapshot(plugins: PluginStateSummary[], bootId: string | null): void;
    resetForNewBoot(newBootId: string): void;
    buildSubscriptions(): TopicSubscription[];
    ingestConnectFrame(frame: {
        kind: TopicDeliveryKind;
        topic: string;
        seq: bigint;
        bootId: string;
        nodeId?: string;
        delta?: {
            op: DeltaOp;
            entityId: string;
            entityRevision: bigint;
        };
        contentType: string;
        payload: Uint8Array;
    }, currentBootId: string | null, callbacks: {
        onBootIdInitialized?(bootId: string): void;
        onBootIdChanged(newBootId: string): void;
        onSeqGap(): void;
        onMalformedFrame(): void;
    }): void;
    private notifyTopic;
}
