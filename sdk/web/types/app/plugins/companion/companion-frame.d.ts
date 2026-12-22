import * as React from "react";
import { CompanionRail, type CompanionRailButtonProps, DefaultCompanionRailButton } from "./companion-rail";
export { CompanionRail, type CompanionRailButtonProps, DefaultCompanionRailButton };
export declare function CompanionCard(): React.JSX.Element | null;
export interface CompanionPanelHeaderProps {
    /** 面板 id（和右轨按钮的 id 相同）：标题行插槽按它区分。 */
    panelId: string;
    /** 只有标题：标题后面不放灰字。 */
    title: string;
    /** 面板自带的按钮（插件贡献的按钮排在它们后面、收起按钮前面）。 */
    children?: React.ReactNode;
    /** 这块面板的内容在哪台机器上（名字），写在标题后面；在本机、或者不分机器时不给。 */
    machine?: string;
}
export declare function DefaultCompanionPanelHeader({ panelId, title, children, machine, }: CompanionPanelHeaderProps): React.JSX.Element;
/** 一块面板：标题行（经缝渲染，插件能包装 / 替换）+ 内容。 */
export declare function CompanionPanel({ header, scroll, footer, children, }: {
    header: CompanionPanelHeaderProps;
    scroll?: boolean;
    footer?: React.ReactNode;
    children: React.ReactNode;
}): React.JSX.Element;
