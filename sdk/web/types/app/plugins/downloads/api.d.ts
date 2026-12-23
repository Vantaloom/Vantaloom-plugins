import "cordis"
import type { DownloadConfig, DownloadTask, ParsedUrlMetadata } from "@vantaloom/contracts";
export declare const DOWNLOADS_SERVICE = "downloads";
export interface PluginDownloadDraft {
    callerPluginId: string;
    callerPluginName: string;
    /** 业务产物唯一键（如 `acp-runtime:antigravity`），发起插件用它订阅下载全生命周期。 */
    artifactKey: string;
    url: string;
    suggestedFilename?: string;
    destDir?: string;
    expectedSha256?: string;
    /** 发起插件建议的下载代理（network-proxy 的代理 id）；确认页预选它，用户仍可改。 */
    proxyId?: string;
    /** 目标下载/部署机器 nodeId（缺省本机）。 */
    nodeId?: string;
    callbackMetaJson?: string;
}
export interface StartDownloadInput {
    url: string;
    filename?: string;
    destDir?: string;
    proxyId?: string;
    threads?: number;
    nodeId?: string;
    expectedSha256?: string;
    origin?: PluginDownloadDraft;
}
export interface StartPeerUploadInput {
    localSourcePath: string;
    targetNodeId: string;
    targetNodeName?: string;
    remoteDestPath?: string;
    expectedSha256?: string;
    nodeId?: string;
}
export interface StartPeerDownloadInput {
    sourceNodeId: string;
    sourceNodeName?: string;
    remoteSourcePath: string;
    localDestPath?: string;
    expectedSha256?: string;
    nodeId?: string;
}
export type DownloadCallbackHandler = (task: DownloadTask) => Promise<string | void>;
export interface DownloadsFrontendService {
    forNode?(nodeId: string): DownloadsFrontendService;
    subscribe(listener: () => void): () => void;
    config(nodeId?: string): DownloadConfig | undefined;
    tasks(): readonly DownloadTask[];
    /** 按 `artifactKey` 获取最新一条关联下载任务（无论正在进行、已暂停、已取消、失败或已完成）。 */
    taskForArtifact(artifactKey: string): DownloadTask | undefined;
    /** 当前是否有某插件刚拉起、等待用户在下载页点确认的预填草稿。 */
    pendingDraft(): PluginDownloadDraft | null;
    /** 由外部插件调用：预填下载信息并自动跳转到「定制与扩展 → 下载」引导用户确认代理与开始下载。 */
    requestPluginDownload(draft: PluginDownloadDraft): void;
    clearPendingDraft(): void;
    parseUrl(url: string, proxyId?: string, nodeId?: string): Promise<ParsedUrlMetadata>;
    startDownload(input: StartDownloadInput): Promise<DownloadTask | undefined>;
    startPeerUpload(input: StartPeerUploadInput): Promise<DownloadTask | undefined>;
    startPeerDownload(input: StartPeerDownloadInput): Promise<DownloadTask | undefined>;
    control(taskId: string, action: "pause" | "resume" | "cancel" | "retry" | "remove", deleteFile?: boolean): Promise<void>;
    updateConfig(patch: {
        downloadDir?: string;
        maxConcurrentDownloads?: number;
        defaultThreadsPerTask?: number;
        defaultProxyId?: string;
    }, nodeId?: string): Promise<void>;
    /** 发起插件注册完成回调（如 ACP 插件在压缩包下完后自动解压进私有 bin 目录）。 */
    registerCallbackHandler(callerPluginId: string, handler: DownloadCallbackHandler): () => void;
    /** 当下载已完成但插件后置部署回调失败时，允许显式重新触发回调。 */
    retryCallback?(taskId: string): Promise<void>;
}
declare module "cordis" {
    interface Context {
        downloads: DownloadsFrontendService;
    }
}
export declare function useOptionalDownloads(): DownloadsFrontendService | undefined;
export declare function useDownloadsSnapshot(nodeId?: string): {
    enabled: boolean;
    config: DownloadConfig | undefined;
    tasks: readonly DownloadTask[];
    pendingDraft: PluginDownloadDraft | null;
};
/** 供发起方插件精确订阅自己拉起的下载状态（包含「准备确认中」草稿与真实后端任务，彻底消灭「下载中乱跳回未安装」）。 */
export declare function useArtifactDownloadState(artifactKey: string): {
    downloadsEnabled: boolean;
    isPendingConfirmation: boolean;
    task: DownloadTask | undefined;
};
