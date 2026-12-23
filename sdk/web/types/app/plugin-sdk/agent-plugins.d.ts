import type * as React from "react";
import type { Context } from "cordis";
/** 智能体种类的贡献列表。 */
export declare const ACP_AGENT_KINDS = "acp.agent-kinds";
interface AgentKind {
    runtimeId: string;
    defaultName: string;
    order: number;
    [field: string]: unknown;
}
interface AgentPluginInit extends AgentKind {
    pluginId: string;
    description: string;
}
interface AgentPlugin {
    inject: string[];
    apply: (ctx: Context) => void;
}
/** 一个智能体的整个前端插件：登记种类、图标和设置页。 */
export declare function createAcpAgentPlugin(init: AgentPluginInit): AgentPlugin;
/** 只登记种类和设置页，插件自己写 apply 时用。 */
export declare function registerAcpAgentKindAndSettings(ctx: Context, entry: AgentKind): void;
type IconComponent = React.ComponentType<{
    size?: number | string;
    className?: string;
    style?: React.CSSProperties;
}>;
/** 厂商图标包成工作台统一的尺寸，有彩色的用彩色。 */
export declare function createLobeAgentBrandIcon(icon: IconComponent & {
    Color?: IconComponent;
}, displayName: string): React.ComponentType<{
    className?: string;
}>;
/** 智能体的种类：先看写明的，没写的按「<种类>--<后缀>」的命名取前半。 */
export declare function resolveAcpBaseRuntimeId(runtimeId: string | undefined, baseRuntimeId?: string, overrideBaseRuntimeId?: string): string;
/** 按智能体或它的种类找登记的条目；登记了几个时用最后一个。 */
export declare function pickAcpAgentKind<T extends {
    runtimeId: string;
}>(entries: readonly T[], runtimeOrBaseId: string | undefined, explicitBaseId?: string): T | undefined;
export {};
