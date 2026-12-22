export type Locale = "zh" | "en";
export type MessageParams = Record<string, string | number>;
export interface MessageBundle {
    readonly zh: Readonly<Record<string, string>>;
    readonly en?: Readonly<Record<string, string>>;
}
export declare function getLocale(): Locale;
/** 切换当前语言（只改内存与 <html lang>）。要记住就经 core.settings 的 updateGeneral 写后端。 */
export declare function setLocale(next: Locale): void;
/**
 * 为插件注册中英文词典，返回注销函数（配合 Cordis `ctx.effect(...)` 实现停用即撤下）。
 */
export declare function registerMessages(ns: string, bundle: MessageBundle, pluginId?: string | readonly string[]): () => void;
/** 非组件场景取文案：按当前语言取，en 缺失时安全回落 zh，词典缺失时回落 key。 */
export declare function t(ns: string, key: string, params?: MessageParams): string;
/** 取插件的 name / summary 译文（停用或无译文时安全回落 fallback）。 */
export declare function tPluginMeta(pluginId: string, field: "name" | "summary", fallback: string): string;
/** 翻译内核已登记的静态中文标签（en 模式下查活跃插件词典，可选优先命名空间，未命中回落原文）。 */
export declare function tLabel(raw: string, preferredNs?: string): string;
export declare function useLocale(): Locale;
export type TFunction = (key: string, params?: MessageParams) => string;
export declare function useT(ns: string): TFunction;
export declare function usePluginMeta(): (pluginId: string, field: "name" | "summary", fallback: string) => string;
export declare function useTranslateLabel(): (raw: string, preferredNs?: string) => string;
