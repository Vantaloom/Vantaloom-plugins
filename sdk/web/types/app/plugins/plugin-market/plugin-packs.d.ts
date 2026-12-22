import type { InstalledMarketPlugin } from "./api";
/** Vantaloom 自己的插件：「快速安装」会把停用着的启用。 */
export declare function isWorkbenchPluginId(id: string): boolean;
/** 已装的插件包与领域包认领了哪些插件：插件 id → 认领它的插件包 id（一个插件可属于几个包）。 */
export declare function packClaims(installed: readonly Pick<InstalledMarketPlugin, "id" | "kind" | "members">[]): ReadonlyMap<string, readonly string[]>;
