import type { BackendService } from "./backend-service";
import type { PluginManagerService } from "./plugin-manager";
import type { KernelPluginState, ManagedPluginSnapshot, PluginDescriptor } from "./types";
export type RemotePluginErrorReporter = (pluginId: string, contextMessage: string, error: unknown) => void;
/**
 * Machine-scoped read/toggle view of `PluginManagerService` for remote `nodeId !== "local"`.
 *
 * IRON LAW (L96 Remote Fiber Guard):
 * - Subscribes `KERNEL_TOPICS.plugins` on `backend.forNode(nodeId)` while active UI subscribers exist.
 * - Only exposes snapshot entries actually reported by the remote kernel (`this.kernelStates`),
 *   never fabricating `defaultEnabled` while loading and never leaking frontend-only local plugins.
 * - Calls `setPluginEnabledRemote(id, enabled, nodeId)` on toggle with optimistic state + rollback on error.
 * - NEVER mounts, unmounts, or mutates local browser window Cordis plugin fibers!
 */
export declare class RemotePluginManagerView {
    readonly nodeId: string;
    private readonly root;
    private readonly scopedBackend;
    private readonly onError?;
    private readonly listeners;
    private readonly opSeqById;
    private kernelStates;
    private remoteLoaded;
    private cachedList;
    private unsubTopic;
    private unsubRoot;
    private pullInflight;
    private lastError;
    constructor(root: PluginManagerService, scopedBackend: BackendService, nodeId: string, onError?: RemotePluginErrorReporter);
    forNode: (nodeId: string) => PluginManagerService;
    whenDeclared: () => Promise<void>;
    settled: () => Promise<void>;
    getLastError: () => {
        pluginId: string;
        error: unknown;
    } | null;
    private reportRemoteError;
    private syncTopicSnapshotIfAvailable;
    private applyRemoteStates;
    private ensureRemoteBinding;
    private releaseRemoteBindingIfIdle;
    private pullListPluginsFallback;
    subscribe: (listener: () => void) => (() => void);
    kernelPlugins: () => readonly KernelPluginState[];
    getSnapshot: () => ReadonlyArray<ManagedPluginSnapshot>;
    setEnabled: (id: string, enabled: boolean) => Promise<void>;
    enable: (id: string) => Promise<void>;
    disable: (id: string) => Promise<void>;
    toggle: (id: string) => void;
    register(_descriptor: PluginDescriptor): void;
    registerBatch(_descriptors: readonly PluginDescriptor[]): void;
    getRegisteredDescriptors: () => readonly PluginDescriptor[];
}
