import * as React from "react";
import { type RegionLoadingProps } from "@vantaloom/plugin-sdk/shared/loading-state";
export declare function BrandLiquidLogo({ progress, className, }: {
    /** 0..1 的确定进度；不传时播放循环自底向上注满动画。 */
    progress?: number | null;
    className?: string;
}): React.JSX.Element;
export declare function BrandLiquidLoadingState({ label, detail, loaded, total, delayMs, className, }: RegionLoadingProps): React.JSX.Element;
