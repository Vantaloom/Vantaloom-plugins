import "cordis"
import type * as React from "react";
import type { LabelText } from "@vantaloom/workbench-kernel";
export declare const SETTINGS_DIALOGS = "settings.dialogs";
/** 某个弹窗的页（贡献列表）。 */
export declare const settingsPagesList: (dialogId: string) => string;
/**
 * 「设置」弹窗左栏的三个分组（L71）：页的 group 用这里的 id。不在这里的组落到最后的「其他」。
 *   · general 通用：通用、账号、外观、快捷键、插件；
 *   · agent 智能体：模型网关、智能体总页与各家智能体、输入请求（这几页钉了才列）；
 *   · resources 网络与资源：网络代理、下载（钉了才列）、存储、快照规则、任务管理器。
 */
export declare const SETTINGS_PAGE_GROUPS: {
    readonly general: "general";
    readonly agent: "agent";
    readonly resources: "resources";
};
/** 三个内置弹窗的 id。 */
export declare const SETTINGS_DIALOG_IDS: {
    readonly settings: "settings";
    readonly extensions: "extensions";
    readonly help: "help";
};
export interface SettingsDialogEntry {
    id: string;
    order?: number;
    /** 左栏顶上的大标题（「设置」「定制与扩展」）。 */
    title: LabelText;
    /** 左栏搜索框的占位字；缺省「搜索…」。 */
    searchPlaceholder?: LabelText;
    /** 左栏的分组，按这个顺序；首组通常没有组名。没有页的组不显示，页的 group 不在这里的落到最后。 */
    groups: ReadonlyArray<{
        id: string;
        label?: LabelText;
    }>;
    /**
     * 哪些页进左栏（钩子：在弹窗里调用，可以订阅自己的状态）。返回 false 的页照样能翻到（事件 / 页内跳转），
     * 只是左栏里不列；不给 = 全列。「定制与扩展」用它只列钉住的插件设置。
     */
    useNavFilter?: () => (page: SettingsPageEntry, owner: string | undefined) => boolean;
    /** 正显示着的页不在左栏里时，临时缩进挂在这一页下面（让人知道自己在哪）。 */
    transientParent?: string;
}
export interface SettingsPageEntry {
    id: string;
    /** 归到弹窗的哪个分组（SettingsDialogEntry.groups 里的 id）。 */
    group: string;
    order?: number;
    /** 一个扩展有不止一页时，后几页挂在它的主页下面（左栏里缩进一级）。 */
    parent?: string;
    label: LabelText;
    /** 左栏导航里的图标。 */
    icon?: React.ComponentType<{
        className?: string;
    }>;
    /** 一句话说明，搜索时也匹配它。 */
    description?: LabelText;
    /** scroll：外壳提供滚动列；fill：页面自管滚动 / 布局。 */
    mode: "scroll" | "fill";
    /**
     * 机器作用域（L96）：
     * - `"machine"`（默认）：随弹窗顶栏机器标签切换 `createMachineScopedContext(ctx, effectiveNodeId)`；
     * - `"user"`：个人/本机界面偏好页（通用、外观、快捷键、语法高亮、账号、帮助），锚定本机且不显示机器切换条。
     */
    scope?: "machine" | "user";
    /** fill 页全宽（日志 / 表格类）。 */
    wide?: boolean;
    /** 页面自带小标题时把页顶大标题收成 sr-only。 */
    hidePageHeader?: boolean;
    /**
     * 为 true 时代表插件选择了「可钉入设置页面」的注册：默认不会直接显示在「设置」左栏，
     * 需由用户在「定制与扩展 → 已安装插件」中点击「钉到设置页面」后才会钉过去显示。
     */
    requiresPin?: boolean;
    /** 用户还没动过钉住时，这一页默认就钉着（两个弹窗都认）。 */
    pinnedByDefault?: boolean;
    /** 页的内容；还没做的页不给，只有页头。 */
    render?: () => React.ReactNode;
}
export interface SettingsMachineBarProps {
    activeNodeId: string;
    onSelectNode: (nodeId: string) => void;
    scope: "machine" | "user";
}
export declare const SETTINGS_SEAMS: {
    readonly machineBar: "settings.machine-bar";
};
export declare const SETTINGS_EVENTS: {
    readonly open: "settings/open";
    readonly close: "settings/close";
    readonly visibilityChanged: "settings/visibility-changed";
};
declare module "cordis" {
    interface Events {
        "settings/open"(dialogId: string, pageId?: string, targetNodeId?: string): void;
        "settings/close"(): void;
        "settings/visibility-changed"(open: boolean, dialogId: string | null): void;
    }
}
