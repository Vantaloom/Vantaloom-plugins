import type * as React from "react";
declare function activateOnKey(event: React.KeyboardEvent<HTMLElement>): void;
export declare const activatableRowProps: {
    readonly tabIndex: 0;
    readonly onKeyDown: typeof activateOnKey;
    readonly "data-activatable": "";
};
export declare const activatableProps: {
    readonly tabIndex: 0;
    readonly onKeyDown: typeof activateOnKey;
    readonly "data-activatable": "";
    readonly role: "button";
};
export {};
