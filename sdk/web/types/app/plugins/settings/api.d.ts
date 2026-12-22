export { SettingsWindow, type SettingsWindowGroup, type SettingsWindowPage, } from "./settings-window";
import type { UiStateBinding, UiStateHandle, UiStateService } from "./contract";
export type SendKeyPreference = "enter" | "mod_enter";
export interface GeneralPrefs {
    locale: "zh" | "en";
    sendKeyMode: SendKeyPreference;
    desktopNotifications: boolean;
    soundOnComplete: boolean;
    autoLockMinutes: number;
    restoreWindowsOnLaunch: boolean;
}
export interface AppearancePrefs {
    colorMode: "dark" | "light";
    uiScalePercent: number;
    codeFontSizePx: number;
    pinInnerSidebar: boolean;
    showWindowChrome: boolean;
}
export interface ShortcutItem {
    actionId: string;
    defaultKeys: string;
    customKeys: string;
}
export interface DiagnosticsPolicyPrefs {
    captureRequests: boolean;
    reportCrashSummaries: boolean;
    slowThresholdMs: number;
}
export interface DiagnosticRecord {
    entryId: string;
    occurredAtUnixMs: number;
    source: string;
    method: string;
    nodeId: string;
    statusCode: number;
    durationMs: number;
    errorMessage: string;
}
export interface DiagnosticsView {
    items: readonly DiagnosticRecord[];
    totalCount: number;
    errorCount: number;
    avgDurationMs: number;
    loading: boolean;
}
export type StorageTierKey = "conversations" | "blobs" | "diagnostics" | "pluginsCache" | "temp";
export interface StorageBucketItem {
    tier: StorageTierKey;
    byteSize: number;
    fileCount: number;
    cleanable: boolean;
}
export interface RuntimeMemoryView {
    heapInUseBytes: number;
    heapSysBytes: number;
    heapObjects: number;
    goroutines: number;
    gcCycles: number;
    lastGcPauseUs: number;
}
export interface StorageUsageView {
    dataRootPath: string;
    totalBytes: number;
    buckets: readonly StorageBucketItem[];
    memory: RuntimeMemoryView;
    loading: boolean;
}
export interface CoreSettingsState {
    revision: bigint;
    general: GeneralPrefs;
    appearance: AppearancePrefs;
    shortcuts: readonly ShortcutItem[];
    diagnosticsPolicy: DiagnosticsPolicyPrefs;
}
export declare const CORE_SETTINGS_SERVICE = "coreSettings";
export interface CoreSettingsService {
    subscribe(listener: () => void): () => void;
    get(): CoreSettingsState;
    updateGeneral(patch: Partial<GeneralPrefs>): Promise<void>;
    updateAppearance(patch: Partial<AppearancePrefs>): Promise<void>;
    setShortcut(actionId: string, customKeys: string): Promise<void>;
    resetAllShortcuts(): Promise<void>;
    updateDiagnosticsPolicy(patch: Partial<DiagnosticsPolicyPrefs>): Promise<void>;
    /** 用户钉进「设置」弹窗左栏的插件键（后端界面状态 core.settings / pinnedPages，跟着用户走）。 */
    pinnedPlugins(): readonly string[];
    togglePinnedPlugin(pinKey: string): void;
}
declare module "cordis" {
    interface Context {
        coreSettings: CoreSettingsService;
        uiState: UiStateService;
    }
}
export { decodeBoolean, decodeStringList, definedEntries, parseLegacyJson, SETTINGS_REVISIONS_TOPIC, toggleListItem, UI_STATE_SERVICE, type UiStateBinding, type UiStateEntries, type UiStateHandle, type UiStateLegacy, type UiStateService, } from "./contract";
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
/** 已由用户在「定制与扩展 → 已安装插件」中主动钉入「设置」弹窗左栏的插件键列表。 */
export declare function useSettingsPinnedPlugins(): readonly string[];
/** 钉入 / 取消钉入「设置」弹窗左栏。 */
export declare function useToggleSettingsPinned(): (pinKey: string) => void;
