import * as React from "react";
type KatexModule = {
    renderToString(tex: string, options?: object): string;
};
export declare function loadKatex(): Promise<KatexModule | null>;
export declare function InlineMath({ tex }: {
    tex: string;
}): React.JSX.Element;
export declare function MathBlock({ tex }: {
    tex: string;
}): React.JSX.Element;
export {};
