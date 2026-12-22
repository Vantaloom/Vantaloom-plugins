import * as React from "react";
export interface StatefulGlyphProps {
    active?: boolean;
    className?: string;
}
export declare function RailHomeGlyph({ active, className, }: StatefulGlyphProps): React.JSX.Element;
export declare function RailHelpGlyph({ active, className, }: StatefulGlyphProps): React.JSX.Element;
export declare function RailExtensionsGlyph({ active, className, }: StatefulGlyphProps): React.JSX.Element;
export declare function RailSettingsGlyph({ active, className, }: StatefulGlyphProps): React.JSX.Element;
export declare function RailProjectFolderGlyph({ active, className, }: StatefulGlyphProps): React.JSX.Element;
/**
 * Git 审查：两条分支 + 指回主干的箭头。选中时三个节点变实心、线加粗。
 * 未选中态是**一条路径**：侧栏图标的颜色带透明度（浅色 text-foreground/62），分开画的圆和线
 * 在相交处会叠两遍、颜色变深（用户截图）；同一条路径里的重叠只算一次。
 */
export declare function RailReviewGlyph({ active, className, }: StatefulGlyphProps): React.JSX.Element;
/** 自定义智能体：2×2 四个圆（会话面板标题行、会话行小标、筛选项共用）。 */
export declare function AgentsGlyph({ className }: {
    className?: string;
}): React.JSX.Element;
/**
 * 终端：圆角方框里一个提示符。未选中态框和提示符是**一条路径**（颜色带透明度，分开画会在相交处叠深，见审查图标的说明）；
 * 选中时框填实、提示符镂空。
 */
export declare function RailTerminalGlyph({ active, className }: StatefulGlyphProps): React.JSX.Element;
