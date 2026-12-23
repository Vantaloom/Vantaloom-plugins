import "../../../../../ambient"
import "cordis"
import * as React from "react";
export declare const SYNTAX_HIGHLIGHT_SERVICE = "syntaxHighlight";
export declare const SYNTAX_HIGHLIGHT_SETTINGS_PAGE = "syntax-highlight";
export type SyntaxThemeId = "vantaloom" | "github" | "catppuccin" | "nord" | "solar" | "custom";
export interface SyntaxTokenPalette {
    plain: string;
    comment: string;
    keyword: string;
    string: string;
    constant: string;
    function: string;
    type: string;
    tag: string;
    accent: string;
}
export interface SyntaxThemePair {
    id: Exclude<SyntaxThemeId, "custom">;
    dark: SyntaxTokenPalette;
    light: SyntaxTokenPalette;
}
export interface SyntaxHighlightState {
    enabled: boolean;
    themeId: SyntaxThemeId;
    customDark: SyntaxTokenPalette;
    customLight: SyntaxTokenPalette;
}
export interface SyntaxHighlightService {
    subscribe(listener: () => void): () => void;
    getState(): SyntaxHighlightState;
    setTheme(themeId: SyntaxThemeId): Promise<void>;
    updateCustomColor(mode: "dark" | "light", slot: keyof SyntaxTokenPalette, hex: string): Promise<void>;
    copyPresetToCustom(presetId: Exclude<SyntaxThemeId, "custom">): Promise<void>;
    resetCustom(): Promise<void>;
    resolveLanguage(pathOrLang: string): string;
    highlightCode(code: string, langOrPath: string): React.ReactNode;
}
declare module "cordis" {
    interface Context {
        syntaxHighlight?: SyntaxHighlightService;
    }
}
export declare function useSyntaxHighlightService(): SyntaxHighlightService | undefined;
export declare function useSyntaxHighlightState(): SyntaxHighlightState | undefined;
