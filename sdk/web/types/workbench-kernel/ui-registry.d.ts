import * as React from "react";
import { Context, Service } from "cordis";
import type { SeamWrapper, SlotItem } from "./types";
export declare const WorkbenchReactContext: React.Context<Context | null>;
/**
 * 给界面用的 ctx。Cordis 每次取 `ctx.<服务>` 都现包一层代理：放进 hook 的依赖里，每次渲染都算「变了」，
 * 一个「取数据 → setState」的 effect 就成了停不下来的请求。这里让同一个服务每次取到的都是同一个对象，
 * 服务被换掉（插件重装、重启）才换。
 */
export declare function steadyContext(ctx: Context): Context;
export declare function useWorkbench(): Context;
export declare function useOptionalWorkbench(): Context | null;
/** 贡献列表的条目：只带数据、按 order 排序（同 order 按注册先后）。 */
export interface ContributionEntry {
    id: string;
    order?: number;
}
export interface InternalSlotItem {
    sn: number;
    id: string;
    order: number;
    owner: string;
    render: (ctx: any) => React.ReactNode;
}
/**
 * 同一个贡献列表 / 插槽里 id 相同的条目：**后注册的取代先注册的**（先注册的那份还留着，后来者停用后它
 * 自动回来）。插件靠它换掉某一条内置条目，而不必整块覆盖——比如用同一个 id 登记一条「重命名」就替换了
 * 内置的那条。排在哪由取胜那条自己的 order 决定。
 */
export declare function latestById<T extends {
    sn: number;
}>(records: ReadonlyArray<T>, idOf: (record: T) => string): T[];
export declare class UIService extends Service {
    static provide: string;
    private version;
    private listeners;
    private snCounter;
    private seams;
    private slots;
    private slotSnapshots;
    private lists;
    /** `${列表或插槽 id}\n${条目 id}` → 叠在这一条上的包装，按登记先后由里到外。 */
    private decorations;
    private listSnapshots;
    private ownerSnapshots;
    constructor(ctx: Context);
    subscribe: (listener: () => void) => (() => void);
    getVersion: () => number;
    private bump;
    private ensureSeam;
    private invalidateSeam;
    defineSeam<P = Record<string, unknown>>(seamId: string, defaultComponent: React.ComponentType<P>): void;
    override<P = Record<string, unknown>>(seamId: string, component: React.ComponentType<P>, priority?: number): void;
    wrap<P = Record<string, unknown>>(seamId: string, wrapper: SeamWrapper<P>, priority?: number): void;
    resolveSeam<P = Record<string, unknown>>(seamId: string): {
        Component: React.ComponentType<P> | null;
        Fallback: React.ComponentType<P> | null;
        rev: number;
    };
    contributeSlot<TContext = void>(slotId: string, item: SlotItem<TContext>): void;
    contribute<T extends ContributionEntry>(listId: string, entry: T): () => void;
    /**
     * 包住列表或插槽里的某一条（不管是谁登记的）：wrap 拿到现在这一条，返回改过的一条——加点东西、换个 render、
     * 有条件地换掉都行。id 不能改。取代 = 用同一个 id 再登记一条；只想在原来的基础上改，用这个。停用插件后自动还原。
     */
    decorate<T extends {
        id: string;
    }>(listOrSlotId: string, entryId: string, wrap: (entry: T) => T): void;
    private decorated;
    getContributions<T extends ContributionEntry>(listId: string): ReadonlyArray<T>;
    getContributionOwners(listId: string): ReadonlyMap<string, string>;
    getSlotItems(slotId: string): ReadonlyArray<InternalSlotItem>;
}
