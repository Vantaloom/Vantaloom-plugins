import * as React from "react";
export declare function ComposerMenuProvider({ children, }: {
    children: React.ReactNode;
}): React.JSX.Element;
export declare function useComposerMenu(): {
    open?: boolean;
    onOpenChange?: (open: boolean) => void;
};
