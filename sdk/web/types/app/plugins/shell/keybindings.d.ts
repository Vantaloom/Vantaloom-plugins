import "cordis"
import { type Context, Service } from "@vantaloom/workbench-kernel";
export declare const KEYBINDINGS_SERVICE = "keybindings";
export declare class KeybindingsService extends Service {
    static provide: string;
    private custom;
    private readonly listeners;
    constructor(ctx: Context);
    subscribe: (listener: () => void) => (() => void);
    /** 用户改过的键：动作 id → 按键写法。 */
    getCustom: () => Readonly<Record<string, string>>;
    setCustom: (keys: Readonly<Record<string, string>>) => void;
}
declare module "cordis" {
    interface Context {
        keybindings: KeybindingsService;
    }
}
/** 用户改过的键：动作 id → 按键写法。 */
export declare function useCustomKeys(): Readonly<Record<string, string>>;
/** 某个动作现在的键，写在气泡和菜单里（"Ctrl+B"，Mac 上 "⌘+B"）；没有这个动作时 undefined。 */
export declare function useKeyLabel(actionId: string): string | undefined;
