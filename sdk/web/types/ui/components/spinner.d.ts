import { type VariantProps } from "class-variance-authority";
declare const spinnerVariants: (props?: ({
    size?: "default" | "xs" | "sm" | "lg" | "xl" | null | undefined;
    variant?: "default" | "primary" | "muted" | null | undefined;
} & import("class-variance-authority/types").ClassProp) | undefined) => string;
declare function Spinner({ className, size, variant, ...props }: React.ComponentProps<"svg"> & VariantProps<typeof spinnerVariants>): import("react").JSX.Element;
export { Spinner, spinnerVariants };
