import type { KernelPluginState } from "./types";
/** 一条内核插件摘要（任一种写法）→ 统一的样子；没有 id 的丢掉。 */
export declare function normalizeKernelPluginState(raw: unknown): KernelPluginState | null;
/** 一整份内核插件列表；不是数组就是 null（不当成「内核里一个插件都没有」）。 */
export declare function normalizeKernelPluginStates(raw: unknown): KernelPluginState[] | null;
