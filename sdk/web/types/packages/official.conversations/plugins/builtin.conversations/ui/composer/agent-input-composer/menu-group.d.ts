import * as React from "react";
export declare function ComposerMenuProvider({ children, }: {
    children: React.ReactNode;
}): import("react/jsx-runtime").JSX.Element;
export declare function useComposerMenu(): {
    open?: boolean;
    onOpenChange?: (open: boolean) => void;
};
