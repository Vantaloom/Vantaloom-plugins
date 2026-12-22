import type { Context, PluginDescriptor } from "@vantaloom/workbench-kernel";
import { type AcpAgentKindEntry } from "./extension-points";
export interface AcpAgentPluginInit extends Omit<AcpAgentKindEntry, "id"> {
    id?: string;
    description: string;
    defaultEnabled?: boolean;
}
export declare function registerAcpAgentKindAndSettings(ctx: Context, entry: Omit<AcpAgentKindEntry, "id"> & {
    id?: string;
}): void;
export declare function createAcpAgentPlugin(init: AcpAgentPluginInit): PluginDescriptor;
