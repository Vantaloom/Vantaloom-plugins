import { Context, Service } from "cordis";
import { UIService } from "./ui-service";
import { ShellService } from "./shell/shell-service";
import { TabsService } from "./tabs/tabs-service";
import { BackendService } from "./backend-service";
import type { WorkbenchTransportOptions } from "./transport/workbench-transport";
import { PluginManagerService } from "./plugin-manager";
import type { PluginDescriptor } from "./types";
declare module "cordis" {
    interface Context {
        ui: UIService;
        shell: ShellService;
        tabs: TabsService;
        backend: BackendService;
        plugins: PluginManagerService;
    }
}
export declare function createWorkbenchKernel(options?: {
    backendEndpoint?: string;
    transport?: WorkbenchTransportOptions;
    plugins?: PluginDescriptor[];
}): Context;
export { Context, Service };
export * from "./types";
export * from "./ui-service";
export * from "./shell/shell-service";
export * from "./tabs/tabs-service";
export * from "./backend-service";
export * from "./mux/mux-protocol";
export * from "./mux/connect-mux-client";
export * from "./transport/workbench-transport";
export * from "./plugin-manager";
export * from "./remote-plugin-manager-view";
export * from "./kernel-plugin-states";
