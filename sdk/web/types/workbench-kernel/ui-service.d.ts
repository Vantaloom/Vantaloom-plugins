import * as React from "react";
import type { Context } from "cordis";
import type { KernelPluginState, ManagedPluginSnapshot } from "./types";
import { PluginViewErrorBoundary, type PluginViewErrorBoundaryProps, type PluginViewFallbackProps, SlotItemErrorBoundary } from "./plugin-error-boundary";
import { type ContributionEntry, latestById, UIService, useOptionalWorkbench, useWorkbench } from "./ui-registry";
export { type ContributionEntry, latestById, PluginViewErrorBoundary, type PluginViewErrorBoundaryProps, type PluginViewFallbackProps, SlotItemErrorBoundary, UIService, useOptionalWorkbench, useWorkbench, };
export declare function WorkbenchProvider({ ctx, children, }: {
    ctx: Context;
    children: React.ReactNode;
}): React.JSX.Element;
export declare function useUIVersion(): number;
export declare function Seam<P extends Record<string, any> = Record<string, never>>({ id, props, renderFailure, }: {
    id: string;
    props?: P;
    renderFailure?: (props: PluginViewFallbackProps) => React.ReactNode;
}): React.ReactElement | null;
export declare function Slot<TContext = void>({ id, context, }: {
    id: string;
    context?: TContext;
}): React.ReactElement | null;
/** 读一个贡献列表（随插件启停自动更新）。 */
export declare function useContributions<T extends ContributionEntry>(listId: string): ReadonlyArray<T>;
/** 一个贡献列表里每一条是哪个插件登记的（条目 id → 插件 id），随插件启停更新。 */
export declare function useContributionOwners(listId: string): ReadonlyMap<string, string>;
export declare function useSlotCount(id: string): number;
/** 内核里的全部插件（L71：含工作台没有描述符的后端插件），跟着内核的 kernel.plugins 变。 */
export declare function useKernelPlugins(): ReadonlyArray<KernelPluginState>;
/** 插件列表（启用 / 停用 / 被谁取代），跟着插件管理器变。 */
export declare function useManagedPlugins(): ReadonlyArray<ManagedPluginSnapshot>;
