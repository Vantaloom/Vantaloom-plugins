import * as React from "react";
import { type UiStateBinding } from "@vantaloom/plugin-sdk/plugins/settings/api";
export type IconType = React.ComponentType<{
    className?: string;
}>;
export interface ChoiceOption {
    label: string;
    icon: IconType;
    disabled?: boolean;
}
export interface FilterOption {
    value: string;
    label: string;
    offline?: boolean;
    disabled?: boolean;
    leading: React.ReactNode;
}
export interface FilterCategory {
    key: string;
    label: string;
    icon: IconType;
    disabled?: boolean;
    options: FilterOption[];
}
export interface VisibilityItem {
    key: string;
    label: string;
    disabled?: boolean;
}
export interface ViewState {
    sort: string;
    group?: string;
    filters: Record<string, string[]>;
    /** 行上显示哪些属性。 */
    appearance: Record<string, boolean>;
    revealChildren: boolean;
    /** 是否在列表最底部显示「已归档」分组。 */
    showArchived?: boolean;
}
export interface ViewConfig {
    /** 存在后端界面状态的哪个命名空间、哪个键（筛选设置固定下来一直用；旧的 localStorage 值由 binding 迁移）。 */
    state: {
        binding: UiStateBinding;
        key: string;
    };
    defaults: ViewState;
    sortOptions: Record<string, ChoiceOption>;
    groupOptions?: Record<string, ChoiceOption>;
    filterCategories: FilterCategory[];
    /** 属性可见性里列哪些（键对应 appearance）。 */
    visibilityItems: VisibilityItem[];
    /** 提供了则在视图区显示「显示已归档」开关。 */
    showArchivedLabel?: string | null;
}
export declare function activeFilterCount(view: ViewState): number;
export declare function isDefaultView(view: ViewState, config: ViewConfig): boolean;
/**
 * 把存的视图（后端界面状态里的值，可能没有、可能是旧版本的形状）整理成当前配置认的视图。只按默认值的结构取已知且
 * 当前启用的字段：旧存档里删掉或已置灰禁用的字段不带进来，保证「是不是默认视图」判定准确且不会遗留无法取消的灰色筛选。
 */
export declare function sanitizeView(config: ViewConfig, raw: unknown): ViewState;
/** 面板里用：视图状态（后端界面状态里的那一份）+ 改（写后端，失败退回并弹错）。config 要稳定（模块里或 useMemo）。 */
export declare function useSavedView(config: ViewConfig): readonly [ViewState, (next: ViewState | ((prev: ViewState) => ViewState)) => void];
