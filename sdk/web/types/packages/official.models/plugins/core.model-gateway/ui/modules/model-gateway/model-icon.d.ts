import "../../../../../ambient"
import * as React from "react";
/** 一个模型图标。带 `.Color` 的优先画彩色版。 */
export type ModelIconComponent = React.ComponentType<{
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
export declare function isModelIconRecognized(modelId: string | undefined, options?: {
    vendor?: string;
    defaultModelIcon?: ModelIconComponent;
}): boolean;
/**
 * Renders a crisp `@lobehub/icons` colored/brand glyph for recognized LLM models,
 * and returns `null` when unrecognized so arbitrary custom IDs stay clean without placeholder clutter.
 */
export declare const RecognizedModelIcon: React.NamedExoticComponent<{
    modelId: string | undefined;
    vendor?: string;
    /** 名为 `default` 的模型用的图标（会话的智能体给的；没有就不画）。 */
    defaultModelIcon?: ModelIconComponent;
    className?: string;
}>;
