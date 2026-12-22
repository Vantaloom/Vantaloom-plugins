import type * as React from "react";
import { type VariantProps } from "class-variance-authority";
declare const dotMatrixLoaderVariants: (props?: ({
    size?: "default" | "xs" | "sm" | "lg" | "xl" | null | undefined;
    tone?: "primary" | "default" | "destructive" | "muted" | "inverse" | null | undefined;
    variant?: "pulse" | "wave" | "orbit" | "binary" | null | undefined;
} & import("class-variance-authority/types").ClassProp) | undefined) => string;
declare function DotMatrixLoader({ className, size, tone, variant, animated, speed, style, "aria-label": ariaLabel, ...props }: React.ComponentProps<"span"> & VariantProps<typeof dotMatrixLoaderVariants> & {
    animated?: boolean;
    speed?: number;
}): React.JSX.Element;
export { DotMatrixLoader, dotMatrixLoaderVariants };
