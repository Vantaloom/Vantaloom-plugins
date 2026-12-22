import * as React from "react";
export declare function FadingImage({ src, alt, className, fallback, loading, }: {
    src: string;
    alt: string;
    className?: string;
    fallback: React.ReactNode;
    loading?: "lazy" | "eager";
}): React.JSX.Element;
