import "@vantaloom/plugin-sdk/plugins/drag-drop/extension-points"
import type * as React from "react";
import type { OpenTabOptions, TabInstance } from "@vantaloom/workbench-kernel";
import type { WorkbenchDropHit } from "@vantaloom/plugin-sdk/plugins/drag-drop/extension-points";
export declare const TABS_SEAMS: {
    /** 窗格整块（标签条 + 内容）。props: TabsPaneProps */
    readonly pane: "tabs.pane";
    /** 标签条。props: TabsPaneProps */
    readonly strip: "tabs.strip";
    /** 单个标签。props: TabItemProps（自己画标签时记得调 registerRef，滑块与拖动排序靠它量位置） */
    readonly tab: "tabs.tab";
    /** 标签目录（不是标签：点「+」/ Alt+T、或组里没有标签时显示在内容区）。props: NewTabPageProps */
    readonly newTabPage: "tabs.new-tab-page";
};
export declare const TABS_SLOTS: {
    /** 标签条右侧的按钮（铺满 / 收起…）。用 PaneIconButton。context: TabsPaneProps */
    readonly stripActions: "tabs.strip.actions";
    /** 标签右键菜单里的附加项。context: TabMenuContext */
    readonly tabMenu: "tabs.tab.menu";
    /** 标签目录里的分区（搜索框之下、工具列表之上）。context: NewTabSectionContext */
    readonly newTabSections: "tabs.new-tab.sections";
};
export interface TabsPaneProps {
    /** 标签组（= 会话 id）。 */
    groupId: string;
}
export interface TabItemProps {
    groupId: string;
    tab: TabInstance;
    title: string;
    icon: React.ReactNode;
    active: boolean;
    /** 正在被关掉（播退场）。 */
    exiting: boolean;
    /** 这个标签是挂上之后新开的（播进场）。 */
    entering: boolean;
    /** 拖动排序时这个标签要挪多少（px）。 */
    shift: number;
    /** 正在被拖着的那个（指针还按着）。 */
    dragging: boolean;
    /** 拖动中或松手落位中（选中滑块藏起来，底色画在它自己身上）。 */
    held: boolean;
    /** 位移要不要过渡（拖完落位的那一帧不要）。 */
    animateShift: boolean;
    registerRef: (el: HTMLElement | null) => void;
    onPointerDown: (event: React.PointerEvent<HTMLElement>) => void;
    /**
     * 关闭。用鼠标关的（关闭键 / 中键）传 "pointer"：标签条进入「冻结」——所有标签锁在当前宽度、
     * 被关的那个直接消失，下一个标签的关闭键正好落到鼠标下面；鼠标离开标签条约 1 秒后才恢复自适应宽度。
     */
    onClose: (via?: "pointer") => void;
    /** 冻结中：锁定的宽度（px）。没冻结时为空，宽度自适应。 */
    frozenWidth?: number;
    /** 刚解冻：宽度从锁定值过渡回自适应。 */
    animateWidth: boolean;
}
export interface TabMenuContext {
    groupId: string;
    tab: TabInstance;
    Item: React.ComponentType<{
        onSelect?: () => void;
        children: React.ReactNode;
        className?: string;
    }>;
    Separator: React.ComponentType;
}
export interface NewTabPageProps {
    groupId: string;
    /** 目录正显示着（没有选中的标签）。 */
    active: boolean;
}
export interface NewTabSectionContext {
    groupId: string;
    /** 搜索框里的字（已去掉首尾空白、转小写）；空串 = 不过滤。 */
    query: string;
    /** 打开一个标签（放到最后并选中，目录随之收起）。 */
    open: (kind: string, options?: Omit<OpenTabOptions, "replace">) => void;
}
/** 新标签页里可选的一项：带上这个属性，上下键能在各分区之间走，搜索也据此判断「有没有结果」。 */
export declare const NEW_TAB_ITEM_ATTR = "data-ntp-item";
export declare const TABS_DROP_ATTR = "data-vtl-drop-tabs";
export declare const TABS_DROP_TARGET_ID = "tabs";
export interface TabsDropData {
    groupId: string;
}
export declare function isTabsDropHit(hit: WorkbenchDropHit, groupId: string): boolean;
declare module "@vantaloom/plugin-sdk/plugins/drag-drop/extension-points" {
    interface WorkbenchDragPayload {
        /** 若为 true，允许拖入多标签页区域并触发 onDropToTabs。 */
        canDropOnTabs?: boolean;
        /** 多标签页浮层提示文案覆盖（可选）。 */
        tabDropLabel?: string;
        onDropToTabs?: (groupId: string) => void;
    }
}
