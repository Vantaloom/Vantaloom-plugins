import * as React from "react";
export declare function FadeText({ side, className, children, ...rest }: Omit<React.HTMLAttributes<HTMLSpanElement>, "children"> & {
    side?: "start" | "end";
    children: React.ReactNode;
}): import("react/jsx-runtime").JSX.Element;
