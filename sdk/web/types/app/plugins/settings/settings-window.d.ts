import * as React from "react";
export type SettingsWindowPage = {
    id: string;
    /** 挂在哪一页下面（左栏里缩进一级）。 */
    parent?: string;
    /** 左栏里不列（还能翻到）。 */
    hidden?: boolean;
    label: string;
    /** 页头的图标块（导航仍是纯文字）。 */
    icon?: React.ComponentType<{
        className?: string;
    }>;
    /** 页标题下的一行灰描述。 */
    description?: string;
    /** scroll：外壳提供滚动列；fill：页面自管滚动 / 布局。 */
    mode: "scroll" | "fill";
    scope?: "machine" | "user";
    /** fill 页全宽（日志 / 表格类）。 */
    wide?: boolean;
    /** 页面自带小标题时把页顶大标题收成 sr-only。 */
    hidePageHeader?: boolean;
    /** 还没做的页不给，只有页头。 */
    render?: () => React.ReactNode;
};
export type SettingsWindowGroup = {
    id: string;
    /** 组标签（首组无标签）。 */
    label?: string;
    items: SettingsWindowPage[];
};
export declare function SettingsWindow({ open, section, groups, title, subtitle, headerAction, machineBar, searchPlaceholder, contentKey, ariaLabel, onSectionChange, onClose, }: {
    open: boolean;
    section: string;
    groups: SettingsWindowGroup[];
    /** 左栏顶上的大标题（「设置」「工程设置」「对话设置」）。 */
    title: string;
    /** 标题下的一行灰字（工程名 / 对话标题）。 */
    subtitle?: string;
    /** 标题区的附加动作（「进入对话」）。 */
    headerAction?: React.ReactNode;
    /** 多机作用域切换栏（单机或用户偏好页为 null，不占任何高度）。 */
    machineBar?: React.ReactNode;
    /** 左栏搜索框的占位字（按页名与描述过滤左栏）。 */
    searchPlaceholder?: string;
    /** 变化时整页重挂载（切换目标机器后重新拉数据）。 */
    contentKey?: string;
    ariaLabel?: string;
    onSectionChange: (section: string) => void;
    onClose: () => void;
}): React.JSX.Element | null;
