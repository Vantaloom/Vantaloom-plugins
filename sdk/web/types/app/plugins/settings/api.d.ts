import "cordis"
export { SettingsWindow, type SettingsWindowGroup, type SettingsWindowPage, } from "./settings-window";
import { type UiStateBinding, type UiStateHandle, type UiStateService } from "./contract";
export type SendKeyPreference = "enter" | "mod_enter";
export interface GeneralPrefs {
    locale: "zh" | "en";
    sendKeyMode: SendKeyPreference;
}
export interface AppearancePrefs {
    colorMode: "dark" | "light";
    pinInnerSidebar: boolean;
}
export interface CoreSettingsState {
    revision: bigint;
    general: GeneralPrefs;
    appearance: AppearancePrefs;
    /** 用户改过的快捷键：动作 id → 按键写法。 */
    shortcuts: Readonly<Record<string, string>>;
}
export interface CoreSettingsService {
    subscribe(listener: () => void): () => void;
    get(): CoreSettingsState;
    updateGeneral(patch: Partial<GeneralPrefs>): Promise<void>;
    updateAppearance(patch: Partial<AppearancePrefs>): Promise<void>;
    /** 改一个动作的键；空串 = 恢复默认。 */
    setShortcut(actionId: string, keys: string): Promise<void>;
    resetAllShortcuts(): Promise<void>;
}
declare module "cordis" {
    interface Context {
        coreSettings: CoreSettingsService;
        uiState: UiStateService;
    }
}
export { CORE_SETTINGS_SERVICE, decodeBoolean, decodeStringList, definedEntries, parseLegacyJson, SETTINGS_REVISIONS_TOPIC, toggleListItem, UI_STATE_SERVICE, type UiStateBinding, type UiStateEntries, type UiStateHandle, type UiStateLegacy, type UiStateService, } from "./contract";
export declare function useUiStateService(): UiStateService;
/** 组件里拿一个命名空间的句柄（第一次用时登记，开始取后端的值 / 迁旧值）。 */
export declare function useUiStateHandle(binding: UiStateBinding): UiStateHandle;
/**
 * 一个界面状态键：[值, 改]。decode 把后端存的值（可能是 undefined、形状不对）变成要用的值，必须是稳定的函数
 * （模块里定义的），同一份原值给同一个结果。改的时候给「旧值 → 新值」：先改界面，再按后端的值重算写后端，失败退回并弹错。
 */
export declare function useUiState<T>(binding: UiStateBinding, key: string, decode: (raw: unknown) => T): readonly [T, (next: (prev: T) => T) => void];
export declare function useCoreSettingsService(): CoreSettingsService;
export declare function useCoreSettingsState(): CoreSettingsState;
/** 一个弹窗左栏里钉住了哪些插件（插件 id），和钉上 / 取消（写后端，失败退回并弹错）。 */
export declare function usePins(binding: UiStateBinding, key: string, dialogId: string): readonly [pins: readonly string[], toggle: (pluginId: string) => void];
/** 「设置」弹窗左栏里钉住的插件。 */
export declare const useSettingsPins: () => readonly [pins: readonly string[], toggle: (pluginId: string) => void];
