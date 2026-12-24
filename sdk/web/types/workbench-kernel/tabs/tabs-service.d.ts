import "cordis"
import * as React from "react";
import { Context, Service } from "cordis";
import type { LabelText, RailIconSource } from "../types";
import { TABS_DEFAULT_RATIO, type TabsLayoutSnapshot, type TabsPersistedLayout } from "./tabs-layout-store";
export { TABS_DEFAULT_RATIO };
export type { TabsLayoutSnapshot, TabsPersistedLayout };
export interface TabInstance {
    id: string;
    kind: string;
    title?: string;
    params?: Readonly<Record<string, unknown>>;
    /** 同一类里区分「是不是同一个东西」（文件路径、PR 号）：再开同 key 的就切过去。 */
    key?: string;
}
export interface TabRenderProps {
    tab: TabInstance;
    groupId: string;
    /** 这个标签正在前面（不在前面的标签保持挂载，滚动位置与输入都留着）。 */
    active: boolean;
}
export interface TabKindOption {
    id: string;
    title: LabelText;
    icon: RailIconSource;
    order?: number;
    description?: LabelText;
    /** 新标签页搜索时额外匹配的词。 */
    keywords?: string;
    /** 出现在新标签页的工具列表里（默认 true）。由别处打开的类型（单个文件、PR）给 false。 */
    launcher?: boolean;
    /** 该标签类型尚未制作完成时置灰禁用（在目录中显示为灰色且不可点击或回车打开）。 */
    disabled?: boolean;
    /** 新标签页工具行右侧附加控件。 */
    launcherTrailing?: (ctx: {
        groupId: string;
        open: (options?: Omit<OpenTabOptions, "replace">) => void;
    }) => React.ReactNode;
    /** 自定义新标签页整行的交互包装（例如点击「终端」行本身弹出选机器与终端类型菜单）。 */
    wrapLauncherRow?: (ctx: {
        groupId: string;
        open: (options?: Omit<OpenTabOptions, "replace">) => void;
        row: React.ReactElement;
    }) => React.ReactNode;
    /** 一组里只开一个：再开就切过去（默认 true）。 */
    singleton?: boolean;
    /** 标签上显示的标题（默认是 tab.title ?? 类型标题）。 */
    titleOf?: (tab: TabInstance) => string;
    /** 标签上显示的图标（默认是类型图标 icon）：单个文件的标签按文件类型给彩色图标。 */
    iconOf?: (tab: TabInstance) => React.ReactNode;
    /**
     * 这个标签离开了它的组（关掉、关其它 / 右侧、被同一位置的新内容替换）。插件停用时它的标签跟着撤下，
     * 那时不调（那一类已经注销了）。
     */
    onClose?: (tab: TabInstance, groupId: string) => void;
    /**
     * 插件换了版本，或它依赖的插件换了，它开着的标签默认原样留着，由新版接着画。标签由插件自己按后端的状态开出来的（终端、网页）写 true：
     * 旧的收掉，由新版重新开。
     */
    reopensItself?: boolean;
    /** 只保存列出的资源定位参数和 key。正文、命令、认证信息、标题留在内存。 */
    persistParams?: readonly string[];
    /** 自行补开的标签只在资源真正到达时占回原位，不能从历史记录新建进程。 */
    resourceIds?: (tab: TabInstance) => readonly string[];
    /**
     * 这个标签现在关不得（比如 agent 正在用这个网页）：给原因与「先放开它」的那个动作；能关给 null。
     */
    closeBlocked?: (tab: TabInstance) => TabCloseBlock | null;
    /** 标签条上给这个标签加一圈强调色（agent 正在用它）。 */
    accentOf?: (tab: TabInstance) => "agent" | null;
    render: (props: TabRenderProps) => React.ReactNode;
}
export interface TabGroupSnapshot {
    tabs: ReadonlyArray<TabInstance>;
    /** 前面的标签；null = 显示标签目录。 */
    activeId: string | null;
}
export interface OpenTabOptions {
    title?: string;
    params?: Record<string, unknown>;
    key?: string;
    /** 默认 true。 */
    activate?: boolean;
    /** 用新内容替换这个标签。 */
    replace?: string;
    /** 插到哪：默认在当前标签后面；"end" = 最后。 */
    position?: "afterActive" | "end";
}
export interface TabCloseBlock {
    reason: string;
    release?: {
        label: string;
        run: () => void;
    };
}
declare module "cordis" {
    interface Events {
        /** 试图关一个关不得的标签（界面据此提示、给出「先放开它」的按钮）。 */
        "tabs/close-blocked"(groupId: string, tab: TabInstance, block: TabCloseBlock): void;
        /** 显示标签目录（「+」/ Alt+T）时请求对应 groupId 的搜索框聚焦。 */
        "tabs/focus-launcher"(groupId: string): void;
    }
}
type WorkspaceTab = TabInstance & {
    resources?: readonly string[];
};
type WorkspaceGroup = {
    groupId: string;
    tabs: WorkspaceTab[];
    activeId: string | null;
    recent: string[];
};
export declare class TabsService extends Service {
    static provide: string;
    private listeners;
    private snCounter;
    private idCounter;
    private kinds;
    private kindsSnapshot;
    private groups;
    private readonly dormant;
    private readonly workspaceListeners;
    private focusedGroup;
    /** 有几处正收着标签（holdTabs）。 */
    private holding;
    /** 上一页留下来、种类还没登记的标签。 */
    private readonly awaiting;
    private readonly log;
    private readonly layoutStore;
    constructor(ctx: Context, log?: (source: string, message: string) => void);
    resetAllGroups: () => void;
    subscribe: (listener: () => void) => (() => void);
    private emit;
    registerKind(option: TabKindOption): void;
    /** 关掉种类已经没人提供的标签。 */
    private closeOrphans;
    private storable;
    onWorkspaceChange: (listener: (id: string) => void) => (() => void);
    workspaceGroup: (groupId: string, retiring?: TabKindOption) => WorkspaceGroup;
    /** 远端快照只更新界面，不触发 onClose。资源若先到，沿用本窗口的实例与归属。 */
    applyWorkspace: (saved: WorkspaceGroup[], first: boolean) => void;
    getKinds: () => ReadonlyArray<TabKindOption>;
    getKind: (kindId: string) => TabKindOption | undefined;
    titleOf: (tab: TabInstance) => string;
    private group;
    getGroup: (groupId: string) => TabGroupSnapshot;
    getGroupIds: () => ReadonlyArray<string>;
    ensureGroup: (groupId: string) => void;
    showLauncher: (groupId: string) => void;
    setFocusedGroup: (groupId: string | null) => void;
    getFocusedGroup: () => string | null;
    private nextId;
    open: (groupId: string, kindId: string, options?: OpenTabOptions) => string | null;
    private setActive;
    private removeTab;
    private notifyClosed;
    private blockedReason;
    closeBlock: (groupId: string, tabId: string) => TabCloseBlock | null;
    accentOf: (tab: TabInstance) => "agent" | null;
    close: (groupId: string, tabId: string) => void;
    closeOthers: (groupId: string, tabId: string) => void;
    closeToRight: (groupId: string, tabId: string) => void;
    activate: (groupId: string, tabId: string) => void;
    activateAt: (groupId: string, index: number) => void;
    cycle: (groupId: string, delta: number) => void;
    move: (groupId: string, tabId: string, toIndex: number) => void;
    update: (groupId: string, tabId: string, patch: Partial<Pick<TabInstance, "title" | "params">>) => void;
    duplicate: (groupId: string, tabId: string) => void;
    getLayout: () => TabsLayoutSnapshot;
    setPaneOpen: (open: boolean) => void;
    togglePane: () => void;
    setMaximized: (maximized: boolean) => void;
    toggleMaximized: () => void;
    setFits: (fits: boolean) => void;
    setPeek: (peek: boolean) => void;
    setRatio: (ratio: number) => void;
    /** 回填记住的布局（core.tabs 从后端界面状态取来；不记活动日志）。 */
    restoreLayout: (saved: TabsPersistedLayout) => void;
}
export declare function useTabGroup(groupId: string): TabGroupSnapshot;
export declare function useTabKinds(): ReadonlyArray<TabKindOption>;
export declare function useTabsLayout(): TabsLayoutSnapshot;
