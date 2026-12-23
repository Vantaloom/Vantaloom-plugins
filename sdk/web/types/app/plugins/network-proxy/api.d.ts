import "cordis"
import * as React from "react";
import type { BatchImportFailure, ClashNodeSummary, ProxyItem, SelectableProxyOption, UnparsedSubscriptionProxy } from "@vantaloom/contracts";
import { normalizeProxyBinding, type ProxyOptionLabels } from "./proxy-list-model";
/** L63 之前钉到订阅成员的绑定（`<订阅 id>::<成员名>`）现在等于绑定这个订阅；显示 / 比较绑定值前先过一遍。 */
export { normalizeProxyBinding };
export declare const NETWORK_PROXY_SERVICE = "networkProxy";
export interface UpsertSingleProxyInput {
    id?: string;
    name?: string;
    enabled?: boolean;
    protocol?: string;
    host?: string;
    port?: number;
    username?: string;
    password?: string;
    rawUri?: string;
    notes?: string;
}
export interface UpsertClashSubscriptionInput {
    id?: string;
    name?: string;
    enabled?: boolean;
    subscriptionUrl?: string;
    inlineContent?: string;
    fetchViaProxyId?: string;
    autoUpdateMinutes?: number;
}
/** 订阅的来源：链接（可经另一个代理拉取）或直接粘贴的内容。 */
export interface SubscriptionSourceInput {
    subscriptionUrl?: string;
    inlineContent?: string;
    fetchViaProxyId?: string;
}
/** 拉取并解析一份订阅的结果（不落盘）：能用的代理与解析不了的条数 / 明细。 */
export interface SubscriptionPreview {
    members: readonly ClashNodeSummary[];
    unparsedCount: number;
    unparsed: readonly UnparsedSubscriptionProxy[];
}
export interface NetworkProxyFrontendService {
    readonly nodeId?: string;
    forNode(nodeId: string): NetworkProxyFrontendService;
    subscribe(listener: () => void): () => void;
    items(): readonly ProxyItem[];
    selectableOptions(): readonly SelectableProxyOption[];
    defaultProxyId(): string;
    probeUrl(): string;
    isProbing(id?: string): boolean;
    isSyncing(id: string): boolean;
    refresh(): Promise<void>;
    upsertSingle(input: UpsertSingleProxyInput): Promise<ProxyItem | undefined>;
    upsertSubscription(input: UpsertClashSubscriptionInput): Promise<ProxyItem | undefined>;
    batchImport(rawLines: string, defaultProtocol?: string): Promise<{
        created: number;
        failed: number;
        failures: readonly BatchImportFailure[];
    }>;
    remove(id: string): Promise<void>;
    syncSubscription(id: string): Promise<ProxyItem | undefined>;
    /** 订阅从此 = 这个成员；所有绑定这个订阅的地方跟着换。 */
    selectSubscriptionMember(id: string, memberName: string): Promise<ProxyItem | undefined>;
    previewSubscription(source: SubscriptionSourceInput): Promise<SubscriptionPreview>;
    /** 从订阅里取一条，落成一条与订阅无关的单条代理。 */
    importSubscriptionMember(params: {
        source: SubscriptionSourceInput;
        memberName: string;
        name?: string;
    }): Promise<ProxyItem | undefined>;
    probe(id?: string, includeGeo?: boolean): Promise<void>;
    setDefaultProxyId(proxyId: string): Promise<void>;
}
declare module "cordis" {
    interface Context {
        networkProxy: NetworkProxyFrontendService;
    }
}
export declare function useOptionalNetworkProxy(): NetworkProxyFrontendService | undefined;
export declare function useNetworkProxySnapshot(machine?: string): {
    enabled: boolean;
    items: readonly ProxyItem[];
    options: readonly SelectableProxyOption[];
    defaultProxyId: string;
};
/** 代理条目在下拉框里的文字（订阅写成「订阅名 · 当前成员」）。 */
export declare function useProxyOptionLabels(): ProxyOptionLabels;
/**
 * 跨插件复用的网络代理下拉框（统一基于 Radix `OptionSelect`；当 `builtin.network-proxy` 停用时返回 `null`）。
 * value 约定：`""` 或 `"direct"` = 直连；`"default"` = 跟随默认代理；其余为具体 `proxyId`。一个订阅只出一项
 * （= 它选中的成员）；旧写法 `subId::nodeName` 显示成那个订阅。
 */
export declare function NetworkProxySelect({ value, onChange, includeFollowDefault, disabled, size, ariaLabel, className, machine, }: {
    value: string;
    onChange: (nextProxyId: string) => void;
    includeFollowDefault?: boolean;
    disabled?: boolean;
    size?: "sm" | "default";
    ariaLabel?: string;
    className?: string;
    machine?: string;
}): React.JSX.Element | null;
