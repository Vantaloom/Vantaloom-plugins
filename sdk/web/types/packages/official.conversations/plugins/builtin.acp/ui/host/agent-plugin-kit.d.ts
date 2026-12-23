import type { Context, PluginDescriptor } from "@vantaloom/workbench-kernel";
import { type AcpAgentKindEntry } from "../modules/acp/extension-points";
export interface AcpAgentPluginInit extends Omit<AcpAgentKindEntry, "id"> {
    id?: string;
    defaultEnabled?: boolean;
    /** 用户还没动过钉住时，设置页默认就在「设置」左栏里。 */
    pinnedByDefault?: boolean;
}
export declare function registerAcpAgentKindAndSettings(ctx: Context, { pinnedByDefault, ...entry }: Omit<AcpAgentKindEntry, "id"> & Pick<AcpAgentPluginInit, "id" | "pinnedByDefault">): void;
export declare function createAcpAgentPlugin(init: AcpAgentPluginInit): PluginDescriptor;
