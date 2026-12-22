import type * as React from "react";
import type { Context } from "cordis";
import type { createLobeAgentBrandIcon } from "@vantaloom/plugin-sdk/plugins/acp/api";
import type { SETTINGS_DIALOG_IDS, SETTINGS_EVENTS, settingsPagesList } from "@vantaloom/plugin-sdk/plugins/settings/extension-points";
export { ACP_AGENT_KINDS, pickAcpAgentKind, resolveAcpBaseRuntimeId } from "@vantaloom/plugin-sdk/plugins/acp/extension-points";
export { Hint } from "@vantaloom/plugin-sdk/shared/hint";
export { MENU_CONTENT_CLASS } from "@vantaloom/plugin-sdk/shared/menu";
export { MODEL_GATEWAY_SERVICE } from "@vantaloom/plugin-sdk/plugins/model-gateway/api";
export { PluginCrashCard } from "@vantaloom/plugin-sdk/shared/plugin-crash-card";
export { PluginViewErrorBoundary, Seam, Slot, useContributions, useKernelPlugins, useManagedPlugins, useOptionalWorkbench, useWorkbench, } from "@vantaloom/workbench-kernel";
export { SETTINGS_DIALOG_IDS, SETTINGS_EVENTS, SETTINGS_PAGE_GROUPS, settingsPagesList } from "@vantaloom/plugin-sdk/plugins/settings/extension-points";
export { createAcpAgentPlugin, createLobeAgentBrandIcon, registerAcpAgentKindAndSettings } from "@vantaloom/plugin-sdk/plugins/acp/api";
export { getLocale, registerMessages, t, useLocale, useT } from "@vantaloom/plugin-sdk/shared/i18n";
export type { SettingsPageEntry as SettingsPageContribution } from "@vantaloom/plugin-sdk/plugins/settings/extension-points";
/** 交给 createLobeAgentBrandIcon 用的厂商图标。写明类型，SDK 的类型才不用带上整个图标库。 */
export declare const LobeBrandIcons: Readonly<Record<"Antigravity" | "Claude" | "ClaudeCode" | "Codex" | "Pi", Parameters<typeof createLobeAgentBrandIcon>[0]>>;
/** apply 的第二个参数。 */
export interface DynamicPluginRuntime {
    readonly React: typeof React;
    readonly ctx: Context;
    readonly pluginId: string;
    readonly version: string;
    readonly endpoint: string;
    readonly settingsPageId: string;
    readonly settingsDialogIds: typeof SETTINGS_DIALOG_IDS;
    readonly settingsEvents: typeof SETTINGS_EVENTS;
    readonly settingsPagesList: typeof settingsPagesList;
}
export type VantaloomPluginApply = (ctx: Context, runtime: DynamicPluginRuntime) => void | Promise<void>;
