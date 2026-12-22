export declare const COMPANION_SEAMS: {
    /** 右轨上的一个按钮。props: CompanionRailButtonProps */
    readonly railItem: "shell.rightRail.item";
    /** 面板顶部标题行。props: CompanionPanelHeaderProps */
    readonly panelHeader: "companion.panel.header";
};
export declare const COMPANION_SLOTS: {
    /** 右轨底部（按钮列下方，贴底）。context: void */
    readonly railFooter: "rightRail.footer";
};
/** 某块面板标题行右侧的按钮（收起按钮之前）。用 HeaderIconButton。context: void */
export declare const companionHeaderActions: (panelId: string) => string;
