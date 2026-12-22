import * as React from "react";
export declare function PortalContainerProvider({ container, children, }: {
    container: HTMLElement | null;
    children: React.ReactNode;
}): React.JSX.Element;
/** 给 Radix 各 Portal 的 container：没有 Provider（或给的是 null）时 undefined = body。 */
export declare function usePortalContainer(): HTMLElement | undefined;
