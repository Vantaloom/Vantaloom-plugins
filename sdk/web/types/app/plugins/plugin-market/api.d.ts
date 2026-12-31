import "cordis"
import * as React from "react";
export declare const PLUGIN_MARKET_SERVICE = "pluginMarket";
/** 类别，按市场页上的先后排。 */
export declare const MARKET_CATEGORIES: readonly ["chat", "expert", "channel", "tool", "workspace", "network", "panel", "bot", "pack"];
export type MarketCategory = (typeof MARKET_CATEGORIES)[number];
export declare const MARKET_CATEGORY_LABEL: Record<MarketCategory, string>;
/** 插件要的权限（详情里列出来，装之前看得到）。 */
export type MarketPermission = "network" | "files" | "commands" | "model" | "desktop" | "process" | "storage";
export declare const MARKET_PERMISSION_LABEL: Record<MarketPermission, string>;
/** 一个插件离不开的另一个插件，以及它在这台机器上怎么样。 */
export interface PluginRequirement {
    /** 清单里写的 id：一个包，或领域包里的一个插件。 */
    id: string;
    /** 它所在的包：市场和「已安装插件」里按这个找。 */
    packageId: string;
    name: string;
    /** 最低版本。没有上限：接口只增不删，更新的都能用。 */
    minVersion: string;
    installedVersion?: string;
    /** ok 满足 · off 装着没启用 · install 没装 · update 装着的太旧 · unavailable 市场里没有够新的 */
    state: "ok" | "off" | "install" | "update" | "unavailable";
}
export interface MarketPlugin {
    id: string;
    name: string;
    publisher: string;
    /** Vantaloom 官方发布。 */
    official: boolean;
    category: MarketCategory;
    /** 卡片上那一句（十几个字）。 */
    summary: string;
    /** 详情页的说明（一两段）。 */
    description: string;
    icon: React.ComponentType<{
        className?: string;
    }>;
    /** 图标底色的色相（0–360）。 */
    hue: number;
    version: string;
    updatedDaysAgo: number;
    installs: number;
    /** 解包后的大小。 */
    sizeKb: number;
    /** 它给 Vantaloom 加了什么（「3 个工具」「模型渠道」「工程面板」）。 */
    provides: readonly string[];
    permissions: readonly MarketPermission[];
    /** 装好以后有自己的设置页（专家预设之类的没有）。 */
    hasSettings: boolean;
    /** 插件包（L39）：不运行任何东西，只列一个核心功能要的那几个插件。 */
    kind: MarketPluginKind;
    /** 插件包的成员：市场插件 id 或工作台自带插件 id（builtin.* / core.*）。 */
    members: readonly string[];
    /** 领域包里各插件叫什么；以前发布的版本没写。 */
    memberInfo?: readonly {
        id: string;
        name: string;
        summary?: string;
    }[];
    /** 要的插件接口版本。 */
    api?: string;
    requires?: readonly PluginRequirement[];
}
/** 插件包（pack）只列成员，成员各装各的；领域包（suite）是一个包，里面几个插件一起安装和更新，各有开关。 */
export type MarketPluginKind = "plugin" | "pack" | "suite";
/** 领域包里的一个插件。 */
export interface SuitePlugin {
    id: string;
    name: string;
    summary?: string;
    enabled: boolean;
    hasFrontend: boolean;
    hasSettings: boolean;
    /** 开着却没在运行的原因。 */
    problem?: string;
    /** 原因是缺了它需要的插件，而且补得上（completeNeeds）。 */
    canComplete?: boolean;
}
export interface InstalledMarketPlugin {
    developmentDirectory?: string;
    restoreVersion?: string;
    id: string;
    name?: string;
    version: string;
    enabled: boolean;
    /** 市场上有更新的版本。 */
    latest?: string;
    sha256?: string;
    signatureVerified?: boolean;
    hasFrontend?: boolean;
    installedAt?: number;
    kind: MarketPluginKind;
    members: readonly string[];
    /** 本地 runtime/store 缓存的可秒级离线回退版本列表（最多 3 个）。 */
    rollbackVersions?: readonly string[];
    /** 开着却没在运行的原因：接口版本对不上、界面没有载入。 */
    problem?: string;
    /** 领域包里的插件。 */
    plugins?: readonly SuitePlugin[];
    /** 装着的这一版要的接口版本和插件。 */
    api?: string;
    requires?: readonly PluginRequirement[];
    /** problem 是缺了它需要的插件，而且补得上（completeNeeds）。 */
    canComplete?: boolean;
}
/** 正在进行（或刚失败）的安装、更新、回退、卸载。在后端跑，关掉窗口不打断；每个插件同时只有一个。 */
export interface PluginTask {
    id: string;
    name: string;
    action: "install" | "update" | "rollback" | "uninstall";
    /** 要换成的版本（卸载没有）。 */
    version?: string;
    /** waiting：等正在工作的插件空下来，或等它需要的包先装好。failed：一直留着，直到重试或关掉。 */
    phase: "queued" | "downloading" | "waiting" | "switching" | "failed";
    downloaded: number;
    total: number;
    waitingFor: readonly string[];
    /** 在等正在工作的插件：可以不等，直接切换（会中断它们手上的事）。 */
    canSwitchNow: boolean;
    error?: string;
}
/** 补齐插件包时每个成员的结果（后端 CompletePluginPack）。 */
export interface PackMemberResult {
    pluginId: string;
    /** installed 这次装上 · already 本来就有 · workbench 工作台自带（由工作台启用）· not_in_market 市场里没有 · failed 装失败 */
    outcome: "installed" | "already" | "workbench" | "not_in_market" | "failed";
    error?: string;
}
export type MarketInstallState = "none" | "installing" | "installed";
/** 插件更新源：一个网络 git 仓库（GitHub 只是其中一种），市场目录与插件更新从这些源同步。 */
export interface MarketSource {
    id: string;
    name: string;
    /** https://github.com/owner/repo、git@host:owner/repo.git、ssh://…、git://… 都行。 */
    url: string;
    branch: string;
    enabled: boolean;
    /** 上次同步完的时间（ms）；没同步过是 null。 */
    syncedAt: number | null;
    directBinaryUnlocked?: boolean;
    sourceKind?: string;
}
export type MarketSourceDraft = Pick<MarketSource, "name" | "url" | "branch">;
export interface PluginMarketService {
    readonly nodeId?: string;
    forNode(nodeId: string): PluginMarketService;
    subscribe(listener: () => void): () => void;
    /** 市场目录（同一份数据每次给同一个数组）。 */
    catalog(): readonly MarketPlugin[];
    /** 是否仍在首次拉取市场目录快照。 */
    isInitialLoading?(): boolean;
    /** 从市场装了的（新装的在前）。 */
    installed(): readonly InstalledMarketPlugin[];
    stateOf(id: string): MarketInstallState;
    /** 装、更新、启停要连带动到别的插件时，都先列给用户看，同意了才办。 */
    install(id: string): void;
    /** 直接从本地 `.vtlx` 路径、归档字节（跨机安装）或 https:// URL 安装全栈插件包。 */
    installDirect(pathOrUrl: string | Blob | Uint8Array, expectedSha256?: string, vtlxArchiveBytes?: Uint8Array | ArrayBuffer | Blob): Promise<{
        ok: boolean;
        error?: string;
    }>;
    mountDevelopment(directory: string, id?: string): void;
    uninstall(id: string): void;
    setEnabled(id: string, enabled: boolean): void;
    /** 补齐它需要的插件（装上、更新、启用），补好它就能运行。 */
    completeNeeds(id: string): void;
    update(id: string): void;
    /** 有新版本的全部更新，各排各的。给了 ids 就只更新其中有新版本的。 */
    updateAll(ids?: readonly string[]): void;
    updateError?(id: string): string | undefined;
    tasks(): readonly PluginTask[];
    taskOf(id: string): PluginTask | undefined;
    /** 不等正在工作的插件了。 */
    switchNow(id: string): void;
    /** 取消还没开始切换的任务，或关掉失败的那一条。 */
    cancelTask(id: string): void;
    /** 再试一次失败的任务。 */
    retryTask(id: string): void;
    /** 最近一次取市场目录为什么没成功。 */
    catalogError(): string | undefined;
    /** 秒级离线回退到本地 runtime/store 缓存的历史版本。 */
    rollback(id: string, targetVersion: string): void;
    /** 清理本地 runtime/store 非当前激活的旧版本缓存。 */
    pruneCache(keepHistoryVersions?: number): Promise<{
        removedVersions: number;
        freedBytes: number;
    }>;
    /** 检查更新：给 id 只查这一个，不给查全部；结果是有更新的个数。 */
    checkUpdates(id?: string, releasePluginIds?: readonly string[]): Promise<number>;
    /** 正在检查（id = 这一个；"all" = 全部）。 */
    isChecking(id: string | "all"): boolean;
    sources(): readonly MarketSource[];
    addSource(draft: MarketSourceDraft): void;
    updateSource(id: string, patch: Partial<MarketSourceDraft & Pick<MarketSource, "enabled">>): void;
    removeSource(id: string): void;
    /** 同步一个源，或 "all" 同步全部启用的源。 */
    sync(id: string | "all"): void;
    isSyncing(id: string): boolean;
    /**
     * 补齐插件包：按当前市场设置逐个装上缺的市场成员（后端跑完为止，离开页面不打断）；结果每个成员一条。
     * 后端没跑起来（同一个包已在补齐、连不上）时抛错。
     */
    completePack(packId: string): Promise<readonly PackMemberResult[]>;
    /** 这个插件包最近一轮补齐（正在跑或刚跑完；同一个 workbench 会话里一直留着）。 */
    packCompletion(packId: string): PackCompletion | undefined;
}
/** 一轮补齐的进度：queued 是这一轮去市场装的成员，results 按成员陆续到。 */
export interface PackCompletion {
    running: boolean;
    queued: readonly string[];
    results: readonly PackMemberResult[];
}
export { PluginTaskStatus } from "./plugin-task-status";
declare module "cordis" {
    interface Context {
        pluginMarket: PluginMarketService;
    }
}
export declare function usePluginMarket(): PluginMarketService;
export declare function usePluginMarketValue<T>(select: (service: PluginMarketService) => T): T;
export declare function isGitUrl(url: string): boolean;
export declare function shortGitUrl(url: string): string;
export declare function repoNameOf(url: string): string;
export declare function isGithubUrl(url: string): boolean;
export declare function formatInstalls(count: number): string;
export declare function formatSize(kb: number): string;
export declare function formatDaysAgo(days: number): string;
