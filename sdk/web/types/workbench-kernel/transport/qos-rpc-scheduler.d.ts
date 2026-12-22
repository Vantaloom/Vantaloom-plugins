import { QosTier, RawQosPriority } from "@vantaloom/contracts";
export declare function qosTierToRawPriority(tier: QosTier): RawQosPriority;
export declare function createCommandId(): string;
/**
 * 4-tier QoS preemptive RPC scheduler.
 * `P0_INTERACTIVE` bypasses lower-tier concurrency caps immediately so user keystrokes/cancels never stall.
 */
export declare class QosRpcScheduler {
    private readonly maxConcurrentLowerTierRpcs;
    private activeLowerTierRpcs;
    private readonly rpcQueue;
    constructor(maxConcurrentLowerTierRpcs: number);
    schedule<T>(qos: QosTier, task: (signal: AbortSignal) => Promise<T>, signal?: AbortSignal): Promise<T>;
    clear(): void;
    private executeTask;
    private pump;
}
