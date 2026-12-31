import "cordis"
import { Context, Service } from "cordis";
import type { ExternalPluginDescriptor, KernelPluginState, ManagedPluginSnapshot, PluginDescriptor } from "./types";
declare module "cordis" {
    interface Events {
        "plugins/error"(pluginId: string, error: unknown): void;
    }
}
/**
 * 插件管理：登记、启用、停用与同名服务栈式接替（后启用者取代先来者，停用后自动回卷恢复）。
 * 市场插件的界面（mountExternal）走同一套依赖、接替与失败隔离，只是启停归插件市场管，所以单独放一张表。
 */
export declare class PluginManagerService extends Service {
    static provide: string;
    readonly nodeId: string;
    private entries;
    private externals;
    private remoteViews;
    private providers;
    private listeners;
    private cachedList;
    private queue;
    private pendingQueueOps;
    private syncingRemote;
    /** 内核里的全部插件（L71：工作台没有描述符的后端插件只在这里）。 */
    private kernelStates;
    /** 这次连接（bootId:连上的时刻）；没连着是 null。 */
    private connectionKey;
    private availability;
    private stateGeneration;
    constructor(ctx: Context);
    /** 把登记着的插件报给内核（连着的时候）；同一拍里多次登记只报一次。 */
    private declareScheduled;
    private declareToKernel;
    /** 内核里的全部插件（前端、后端、市场），跟着内核的 kernel.plugins 变；同一份数据给同一个数组。 */
    kernelAvailability: () => "offline" | "loading" | "denied" | "ready";
    private setAvailability;
    kernelPlugins: () => readonly KernelPluginState[];
    private applyKernelStates;
    private reportError;
    private enqueue;
    /** 按内核记着的「用户要的启停」收敛（不按 enabled：被取代 / 熔断的后端插件不该把同 id 的前端插件也停掉）。 */
    private reconcileRemoteStates;
    subscribe: (listener: () => void) => (() => void);
    private emit;
    register(descriptor: PluginDescriptor): void;
    registerBatch(descriptors: readonly PluginDescriptor[]): void;
    private mountEntrySafe;
    private displacedBy;
    /** 接替栈里的 id 可能是内置插件，也可能是市场插件（两边不会重 id，见 mountExternal）。 */
    private providerEntry;
    private pushProvider;
    private activate;
    /** 先请走正在提供同名服务的插件，再挂上自己。只在队列里调用。 */
    private bringUp;
    /** 卸下并让被它取代的插件回来。只在队列里调用。 */
    private takeDown;
    /** 把它占着的服务交还给接替栈里的上一个。那一个提供的别的服务还被占着时，等那边也空出来再回来。 */
    private handBack;
    /**
     * 挂上市场插件的界面。同 id 已经挂着时就是换版本：新的挂载失败，把原来的装回去并抛出原因。
     * 返回还没到位的依赖服务名（空 = 已经生效；它们到位后 Cordis 自动挂上）。
     */
    mountExternal: (next: ExternalPluginDescriptor) => Promise<readonly string[]>;
    /** 卸下市场插件的界面；没挂着就什么都不做。 */
    unmountExternal: (id: string) => Promise<void>;
    /** apply 在 Cordis 里是异步跑的，等它跑完才知道成没成（失败记在 lastError）。 */
    private mounted;
    /** 启停、换版本排同一条队，结果与异常交给调用者。 */
    private runQueued;
    private enqueueLocalDisable;
    private revertLocalEnabledState;
    setEnabled: (id: string, enabled: boolean) => Promise<void>;
    /**
     * 工作台没有描述符、只在内核里的插件（后端插件，L71）：直接经内核 SetPluginEnabled 启停（和前端插件同一个 RPC）。
     * 内核里也没有的 id 什么都不做；市场插件归插件市场启停（它自己还记着一份）。
     */
    private setKernelOnlyEnabled;
    enable: (id: string) => Promise<void>;
    disable: (id: string) => Promise<void>;
    settled: () => Promise<void>;
    toggle: (id: string) => void;
    getRegisteredDescriptors: () => readonly PluginDescriptor[];
    forNode: (nodeId: string) => PluginManagerService;
    getSnapshot: () => ReadonlyArray<ManagedPluginSnapshot>;
}
