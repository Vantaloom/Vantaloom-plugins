type KatexModule = {
    renderToString(tex: string, options?: object): string;
};
export declare function loadKatex(): Promise<KatexModule | null>;
export declare function InlineMath({ tex }: {
    tex: string;
}): import("react/jsx-runtime").JSX.Element;
export declare function MathBlock({ tex }: {
    tex: string;
}): import("react/jsx-runtime").JSX.Element;
export {};
