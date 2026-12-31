import type * as React from "react";
import type { Context } from "cordis";
export interface SlotItem<TContext = void> {
    id: string;
    order?: number;
    owner?: string;
    render: (context: TContext) => React.ReactNode;
}
export type SeamWrapper<P = Record<string, unknown>> = (Original: React.ComponentType<P>, props: P) => React.ReactElement | null;
/** 显示给用户的名字。给函数就每次现取，跟着界面语言走，如 `() => t(NS, "title")`。 */
export type LabelText = string | (() => string);
export type RailSection = "primary" | "pinned" | "footer";
export type RailIconSource = React.ReactNode | ((state: {
    active: boolean;
}) => React.ReactNode);
export interface RailItemOption {
    id: string;
    label: LabelText;
    section: RailSection;
    order?: number;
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
    label: LabelText;
    order?: number;
    /** 按钮右上角的小点（有新内容）。 */
    badge?: boolean;
    icon: RailIconSource;
    panel: () => React.ReactNode;
}
export interface PluginDescriptor {
    id: string;
    name: LabelText;
    /** 给用户看的一句话，十来个字（插件列表里名字旁边那行）。 */
    summary?: LabelText;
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
export interface PluginContribution {
    point: string;
    id: string;
    protocol: number;
    operations: readonly string[];
    label: string;
}
export interface KernelPluginState {
    displayName?: string;
    nodeId?: string;
    revision?: string;
    runtimeState?: number;
    enabled?: boolean;
    problem?: string;
    supersededBy?: string;
    offNeeds?: readonly string[];
    contributions?: readonly PluginContribution[];
    id: string;
    version?: string;
    category: "core" | "builtin" | "market";
    locked: boolean;
    /**
     * 用户要的启停：被取代 / 熔断的插件内核报 enabled = false，但用户没关它，这里仍是 true；只有被关掉的才是 false。
     */
    wanted: boolean;
    /** 它在内核里提供的能力。要找「能做某件事的插件」时按能力找，不按插件 id。 */
    provides: readonly string[];
}
export interface ManagedPluginSnapshot {
    kernelState?: KernelPluginState;
    id: string;
    name: LabelText;
    summary?: LabelText;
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
