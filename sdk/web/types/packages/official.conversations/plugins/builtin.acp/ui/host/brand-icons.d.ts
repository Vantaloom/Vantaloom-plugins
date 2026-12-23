import * as React from "react";
export type LobeBrandIconComp = React.ComponentType<{
    size?: number | string;
    className?: string;
    style?: React.CSSProperties;
}> & {
    Color?: React.ComponentType<{
        size?: number | string;
        className?: string;
        style?: React.CSSProperties;
    }>;
};
/** 将 @lobehub/icons 品牌组件包装为工作台统一尺寸与彩色优先的智能体图标。 */
export declare function createLobeAgentBrandIcon(LobeComp: LobeBrandIconComp, displayName: string): React.ComponentType<{
    className?: string;
}>;
/** 通用厂商 / 工具图标预设键（与已启用智能体插件登记的 runtimeId 合并后供派生智能体图标选择器使用）。 */
export declare const BRAND_ICON_PRESET_KEYS: readonly string[];
export declare function useBrandIconPresetKeys(): readonly string[];
export declare function RuntimeBrandIcon({ runtimeId, baseRuntimeId, iconKey, customIconUrl, className, }: {
    runtimeId: string;
    baseRuntimeId?: string;
    iconKey?: string;
    customIconUrl?: string;
    className?: string;
}): import("react/jsx-runtime").JSX.Element;
export declare function getAcpRuntimeIconComponent(runtimeId: string): React.ComponentType<{
    className?: string;
}>;
