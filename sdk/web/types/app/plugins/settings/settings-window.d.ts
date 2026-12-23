import * as React from "react";
import { type LabelText } from "@vantaloom/workbench-kernel";
export type SettingsWindowPage = {
    id: string;
    /** 挂在哪一页下面（左栏里缩进一级）。 */
    parent?: string;
    /** 左栏里不列（还能翻到）。 */
    hidden?: boolean;
    label: LabelText;
    /** 左栏导航里的图标。 */
    icon?: React.ComponentType<{
        className?: string;
    }>;
    /** 一句话说明，搜索时也匹配它。 */
    description?: LabelText;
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
    label?: LabelText;
    items: SettingsWindowPage[];
};
export declare function SettingsWindow({ open, section, groups, title, subtitle, headerAction, machineBar, searchPlaceholder, contentKey, ariaLabel, onSectionChange, onClose, }: {
    open: boolean;
    section: string;
    groups: SettingsWindowGroup[];
    /** 左栏顶上的大标题（「设置」「工程设置」「对话设置」）。 */
    title: LabelText;
    /** 标题下的一行灰字（工程名 / 对话标题）。 */
    subtitle?: string;
    /** 标题区的附加动作（「进入对话」）。 */
    headerAction?: React.ReactNode;
    /** 多机作用域切换栏（单机或用户偏好页为 null，不占任何高度）。 */
    machineBar?: React.ReactNode;
    /** 左栏搜索框的占位字（按页名与描述过滤左栏）。 */
    searchPlaceholder?: LabelText;
    /** 变化时整页重挂载（切换目标机器后重新拉数据）。 */
    contentKey?: string;
    ariaLabel?: LabelText;
    onSectionChange: (section: string) => void;
    onClose: () => void;
}): React.JSX.Element | null;
