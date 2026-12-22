/** 服务名：ctx.uiState（core.settings 提供）。 */
export declare const UI_STATE_SERVICE = "uiState";
/** 内核主题：通用设置与每个命名空间的版本，写成功后由后端发（别的窗口比版本、取新的）。 */
export declare const SETTINGS_REVISIONS_TOPIC = "settings.revisions";
export interface SettingsRevisionsPayload {
    settingsRevision?: number;
    uiState?: Readonly<Record<string, number>>;
}
/** 旧版存在本机 localStorage 的值：连上后端、这个命名空间还从没写过时迁过去，只迁一次。 */
export interface UiStateLegacy {
    /** 旧的 localStorage 键（迁完删掉）。 */
    readonly keys: readonly string[];
    /**
     * 从旧值算出要迁进后端的条目（状态键 → 值；值是能 JSON 化的东西）。没有旧值给空对象。
     * 旧值不止在 localStorage 时可以是异步的（语法高亮的旧配置在后端插件配置里）。
     */
    read(get: (localStorageKey: string) => string | null): UiStateEntries | Promise<UiStateEntries>;
}
export type UiStateEntries = Readonly<Record<string, unknown>>;
export interface UiStateBinding {
    /** 命名空间 = 拥有这份状态的前端插件 id。 */
    readonly namespace: string;
    readonly legacy?: UiStateLegacy;
}
/** 一个命名空间的句柄。值都是 JSON 能表示的东西；不存在的键给 undefined。 */
export interface UiStateHandle {
    readonly namespace: string;
    get(key: string): unknown;
    subscribe(listener: () => void): () => void;
    /**
     * 改一个键：先改界面，再按后端的值重算一遍写后端（别的窗口先写了就取回来再算，最多重试 3 次）。
     * updater 收到当前值（可能是 undefined），给 undefined = 删掉这个键。失败已弹错并退回，返回 false。
     */
    update(key: string, updater: (prev: unknown) => unknown): Promise<boolean>;
    /** 这一份已经是后端的值（没连上 / 还没取回来时是缓存）。 */
    synced(): boolean;
}
export interface UiStateService {
    /** 用一个命名空间（重复调用拿到同一个句柄）：立刻按缓存给值，连上后端后取后端的值，必要时迁旧值。 */
    use(binding: UiStateBinding): UiStateHandle;
    /**
     * 等这几个命名空间这次连接的取值（与必要的旧值迁移）做完（L71：默认预设写钉住之前，先让本机旧值进后端、进备份）。
     * 没登记过的命名空间不等（没人登记就没有要迁的旧值）。没连上、或有一个取 / 迁失败（已经弹过错）就失败。
     */
    loaded(namespaces: readonly string[]): Promise<void>;
}
/** 字符串列表（钉住的、已读的……）。 */
export declare function decodeStringList(raw: unknown): readonly string[];
/** 钉上 / 取消这一类：列表里有就拿掉，没有就加到最后。 */
export declare function toggleListItem(list: readonly string[], item: string): readonly string[];
/** 布尔开关；不是布尔给 fallback。 */
export declare function decodeBoolean(raw: unknown, fallback: boolean): boolean;
/** 旧 localStorage 值按 JSON 读；读不懂当没有（只用在迁移里）。 */
export declare function parseLegacyJson(raw: string | null): unknown;
/**
 * 只给单测用：一个内存里的句柄（没有后端、没有缓存），记下每次 update，用来测各插件经句柄读写自己的状态。
 * 生产代码一律用 ctx.uiState.use / useUiState。
 */
export declare function createUiStateHandleForTests(namespace: string, initial?: Readonly<Record<string, unknown>>): UiStateHandle & {
    readonly writes: Array<{
        key: string;
        value: unknown;
    }>;
    set(key: string, value: unknown): void;
};
/** 只留有值的条目（迁移时给 read 用：没有旧值的键不迁）。 */
export declare function definedEntries(entries: Readonly<Record<string, unknown>>): UiStateEntries;
