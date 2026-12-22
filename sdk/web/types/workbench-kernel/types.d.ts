import type * as React from "react";
import type { Context } from "cordis";
export interface SlotItem<TContext = void> {
    id: string;
    order?: number;
    owner?: string;
    render: (context: TContext) => React.ReactNode;
}
export type SeamWrapper<P = Record<string, unknown>> = (Original: React.ComponentType<P>, props: P) => React.ReactElement | null;
export type RailSection = "primary" | "pinned" | "footer";
export type RailIconSource = React.ReactNode | ((state: {
    active: boolean;
}) => React.ReactNode);
export interface RailItemOption {
    id: string;
    label: string;
    /** 注册该项的插件 i18n 命名空间（消除左轨组件硬编码插件 id 查表的耦合）。 */
    i18nNs?: string;
    section: RailSection;
    order?: number;
    shortcut?: string;
    badge?: string;
    /** nav：带面板的按钮，点了展开 / 收起内侧栏的这块面板（不切主画布）；action：点了只跑 onSelect（开弹窗之类）。 */
    kind?: "nav" | "action" | "more";
    icon: RailIconSource;
    panel?: () => React.ReactNode;
    onSelect?: (ctx: Context) => void;
}
/**
 * 右外侧边栏上的一个按钮 + 它在伴随卡片里的面板。和左轨不同：悬停不打开，点击才在主画布
 * 右边展开卡片（压缩主画布）；再点一次同一个按钮收起。
 */
export interface CompanionItemOption {
    id: string;
    label: string;
    /** 注册该项的插件 i18n 命名空间（消除伴随卡片栏硬编码插件 id 查表的耦合）。 */
    i18nNs?: string;
    order?: number;
    shortcut?: string;
    /** 按钮右上角的小点（有新内容）。 */
    badge?: boolean;
    icon: RailIconSource;
    panel: () => React.ReactNode;
}
export interface FleetMachine {
    id: string;
    name: string;
    role: string;
    os: string;
    isSelf: boolean;
    online: boolean;
    transport: "local" | "lan" | "p2p" | "direct" | "mesh" | "relay" | "offline";
    statusText: string;
    latencyMs?: number;
}
export interface FleetSummary {
    hub: {
        loggedIn: boolean;
        connected: boolean;
        overlay: boolean;
        lastCheckedAt: string;
        lastError?: string;
    };
    totals: {
        online: number;
        machines: number;
    };
    machines: FleetMachine[];
}
export interface HubProblem {
    severity: "error" | "warn";
    text: string;
}
export interface SelfUpdateState {
    preferredSource?: string;
    availableSources?: string[];
    phase: "idle" | "downloading" | "staged" | "installing" | "error" | "waiting" | "switching" | "completed" | "failed" | "rolledBack";
    canInstall?: boolean;
    errorMessage?: string;
    checking?: boolean;
    pluginCount?: number;
    /** 有插件正在安装或更新（下载、等待、切换）。 */
    pluginBusy?: boolean;
    /** 正在替换某个插件的文件，这一刻不能开始桌面更新。 */
    pluginSwitching?: boolean;
    /** 检查插件更新没成功的原因。 */
    pluginError?: string;
    /** 有插件没装上或没更新成，原因在它的任务里。 */
    pluginFailed?: boolean;
    /** 已下载的字节数。 */
    completed?: number;
    total?: number;
    currentVersion: string;
    latestVersion: string;
    stagedVersion?: string;
    installQueued: boolean;
    percent?: number;
}
export interface BootstrapPayload {
    scenario: string;
    updatedAt: string;
    fleet: FleetSummary;
    hubProblems: HubProblem[];
    selfUpdate: SelfUpdateState;
}
export interface PluginDescriptor {
    id: string;
    name: string;
    description: string;
    /** 给用户看的一句话（插件列表里名字下面那行，十来个字）；description 是写给开发者的。 */
    summary?: string;
    /** 插件列表里的图标（lucide 之类的图标组件）；不给按类别用默认的。 */
    icon?: React.ComponentType<{
        className?: string;
    }>;
    category: "core" | "builtin";
    locked?: boolean;
    defaultEnabled: boolean;
    inject?: string[];
    /**
     * 这个插件提供哪些服务（服务名）。同一个服务只能有一个提供者：后启用的取代先启用的（先来的被卸下，
     * 即使它是 locked），后来者停用时先来的自动回来——和缝 / 插槽 / 标签类型「同 id 后登记的取代先登记的」是同一条规则。
     * 接真后端 = 另写一个 provides 同名服务的插件，不用动仿真插件。
     */
    provides?: readonly string[];
    apply: (ctx: Context) => void;
}
/** 市场插件的界面：和内置插件一样声明依赖、可以接替同名服务；启停与版本归插件市场。 */
export type ExternalPluginDescriptor = Pick<PluginDescriptor, "id" | "name" | "inject" | "provides" | "apply">;
/**
 * 内核记着的一个插件（L71）：前端插件、后端插件、市场插件都在。工作台没有描述符的后端插件只在这里出现。
 */
export interface KernelPluginState {
    id: string;
    version?: string;
    category: "core" | "builtin" | "market";
    locked: boolean;
    /**
     * 用户要的启停：被取代 / 熔断的插件内核报 enabled = false，但用户没关它，这里仍是 true；只有被关掉的才是 false。
     */
    wanted: boolean;
}
export interface ManagedPluginSnapshot {
    id: string;
    name: string;
    description: string;
    summary?: string;
    icon?: React.ComponentType<{
        className?: string;
    }>;
    category: "core" | "builtin";
    locked: boolean;
    enabled: boolean;
    /** 它提供的服务。 */
    provides: readonly string[];
    /** 被哪个插件取代了（同名服务的后来者；那个插件停用后它自动回来）。 */
    supersededBy?: string;
    /** 最近一次初始化或挂载异常摘要（不影响其余基础插件继续工作）。 */
    error?: string;
    effects: string[];
}
