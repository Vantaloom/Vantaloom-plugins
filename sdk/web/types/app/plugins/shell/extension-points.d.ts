import type * as React from "react";
export declare const SHELL_SEAMS: {
    /** 整个外框（顶栏 + 左轨 + 内侧栏 + 主画布 + 右轨 / 伴随卡片）。 */
    readonly frame: "shell.frame";
    /** 顶栏。 */
    readonly titlebar: "shell.titlebar";
    /** 顶栏上的一个图标按钮。 */
    readonly titlebarButton: "shell.titlebar.button";
    /** 顶栏右端的窗口按钮。 */
    readonly windowControls: "shell.titlebar.windowControls";
    /** 左外侧边栏（左轨）。 */
    readonly sidebar: "shell.sidebar";
    /** 左轨上的一个按钮。 */
    readonly sidebarItem: "shell.sidebar.item";
    /** 左内侧边栏的外框（固定展开 / 悬停浮出、面板分层）。 */
    readonly innerSidebar: "shell.innerSidebar";
    /** 主画布（按路由挑视图，见 STAGE_VIEWS）。 */
    readonly main: "shell.main";
    /** 右外侧边栏整条（默认由 core.companion 提供）。 */
    readonly rightRail: "shell.rightRail";
    /** 伴随卡片的外框（默认由 core.companion 提供）。 */
    readonly companion: "shell.companion";
};
export declare const SHELL_SLOTS: {
    /** 工作台右键菜单。context: ContextMenuExtensionProps，按 target.kind 和 scope 选择目标。 */
    readonly contextMenu: "workbench.context-menu";
    /** 顶栏最左（品牌图标 / 内侧栏切换）。 */
    readonly titlebarLeftLeading: "titlebar.leftLeading";
    /** 顶栏左侧按钮组（前后页、机器状态…）。 */
    readonly titlebarLeftActions: "titlebar.leftActions";
    /** 模式切换之后。 */
    readonly titlebarLeftTrailing: "titlebar.leftTrailing";
    /** 顶栏正中（搜索框）。 */
    readonly titlebarCenter: "titlebar.center";
    /** 顶栏右侧状态区（自动归档、系统健康…）。 */
    readonly titlebarStatus: "titlebar.status";
    /** 左轨「更多」菜单里的附加项。 */
    readonly sidebarMoreMenu: "sidebar.moreMenu";
    /** 左轨的置顶区。 */
    readonly sidebarPinned: "sidebar.pinned";
    /** 左轨底部的附加按钮。 */
    readonly sidebarFooterExtra: "sidebar.footerExtra";
    /** 悬浮在主画布上、不占布局的浮层（全局弹窗的宿主等）。 */
    readonly stageOverlay: "stage.overlay";
    /**
     * 左内侧边栏右边浮出的二级面板（收件箱）。和内侧栏在同一个定位容器里：面板 absolute 贴在
     * left = INNER_SIDEBAR_WIDTH（api.ts）处、与内侧栏同高；不论内侧栏固定还是悬浮，它都是浮层、不推主画布。
     * 指针在面板上时用 ctx.shell 的 enterFlyoutSurface / scheduleCloseHoverPanel / retainHoverPanel 挽留悬浮的内侧栏。
     */
    readonly innerSidebarAside: "innerSidebar.aside";
};
/**
 * 顶栏搜索框（全局搜索）的结果来源：各插件按输入的字给结果，一个来源的结果归一组（组按 order 排）。
 * 内置只有侧栏登记的「会话」；设置页、命令、文件……由各自的插件登记。同 id 后登记的取代先登记的。
 */
export declare const SEARCH_PROVIDERS = "shell.search-providers";
export interface SearchHit {
    id: string;
    label: string;
    /** 右边一小段灰字（所在机器、路径……）。 */
    detail?: string;
    icon?: React.ComponentType<{
        className?: string;
    }>;
    run: () => void;
}
export interface SearchProviderEntry {
    id: string;
    order?: number;
    /** 分组标题（渲染时现取，跟着语言走）。 */
    title: () => string;
    /**
     * 按输入的字给结果，可以是异步的；输入为空时可以给「最近」之类的，或者不给。
     * 又输入了别的字时 signal 中止，之后的结果不会显示。
     */
    search: (query: string, signal: AbortSignal) => readonly SearchHit[] | Promise<readonly SearchHit[]>;
}
/**
 * 全局快捷键（外框只挂一个监听）。按键写法：修饰键 Ctrl / Alt / Shift / Meta / Mod（Ctrl 或 ⌘）加一个键，用 + 连起来，
 * 键是字母、数字、\、[、] 之类，或键位名（Space、Enter、F5、ArrowUp、Delete……），按物理键位比，和输入法、大小写无关，
 * 如 "Mod+K"、"Alt+Shift+\"。
 * 修饰键要完全一致。同 id 后登记的取代先登记的。用户改过的键见 api.ts 的 useCustomKeys / useKeyLabel。
 */
export declare const KEYBINDINGS = "shell.keybindings";
export interface KeybindingEntry {
    /** 用户改的键按它记，以后别改名。 */
    id: string;
    order?: number;
    /** 动作的名字（渲染时现取，跟着语言走）。给了就列在设置的「快捷键」页，用户可以改键。 */
    label?: () => string;
    /** 一个或几个按键写法，按下任一个都算。 */
    keys: string | readonly string[];
    /** 不给 = 总生效；给了且返回 false 时这个按键不拦、照常往下传。 */
    when?: () => boolean;
    run: (event: KeyboardEvent) => void;
}
/** 主画布按路由挑一个视图（第一个 match 的）；都不认就显示路由占位。 */
export declare const STAGE_VIEWS = "stage.views";
export interface StageViewEntry {
    id: string;
    order?: number;
    match: (route: string) => boolean;
    render: (route: string) => React.ReactNode;
}
/** 能连到的机器从哪来（取第一条）：登记以后，选机器的地方都出现那些机器。读取一律用服务 `machines`。 */
export declare const MACHINE_SOURCES = "shell.machine-sources";
export interface Machine {
    id: string;
    /** 同一台机器的另一个写法（记录里存的可能是它）。 */
    canonicalId?: string;
    name: string;
    /** GOOS 开头，如 "windows"、"darwin"、"linux"；不知道时为空。 */
    os: string;
    /** 用户给它写的用途。 */
    role?: string;
    isSelf: boolean;
    online: boolean;
    statusText: string;
}
export interface MachineSourceEntry {
    id: string;
    /** 全部机器，本机排第一；没变时给回同一个数组。还没取到时给空的，别给一份只有本机的。 */
    machines: () => readonly Machine[];
    subscribe: (listener: () => void) => () => void;
    /** 去哪一页连接别的机器（「定制与扩展」弹窗里的页 id）。 */
    settingsPage: string;
}
