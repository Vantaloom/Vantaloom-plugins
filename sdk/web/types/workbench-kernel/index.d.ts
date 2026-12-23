import "cordis"
import { Context, Service } from "cordis";
import type { BackendService } from "./backend-service";
import type { PluginManagerService } from "./plugin-manager";
import type { ShellService } from "./shell/shell-service";
import type { TabsService } from "./tabs/tabs-service";
import type { UIService } from "./ui-service";
declare module "cordis" {
    interface Context {
        ui: UIService;
        shell: ShellService;
        tabs: TabsService;
        backend: BackendService;
        plugins: PluginManagerService;
    }
}
export { Context, Service };
/** ctx 上这几个服务的类型。 */
export type { BackendService, PluginManagerService, ShellService, TabsService, UIService };
export { useBackendTopic, useConnectionState } from "./backend-service";
export { ask } from "./notify";
export { COMPANION_DEFAULT_WIDTH, COMPANION_MIN_WIDTH, type ShellActivityEntry, type ShellSnapshot, useShellState, } from "./shell/shell-service";
export { type OpenTabOptions, type TabCloseBlock, type TabGroupSnapshot, type TabInstance, type TabKindOption, type TabRenderProps, TABS_DEFAULT_RATIO, type TabsLayoutSnapshot, useTabGroup, useTabKinds, useTabsLayout, } from "./tabs/tabs-service";
export { KERNEL_TOPICS, type TopicDeliveryEvent, type WorkbenchConnectionPhase, type WorkbenchConnectionSnapshot, type WorkbenchTransport, } from "./transport/workbench-transport";
export type * from "./types";
export { type ContributionEntry, PluginViewErrorBoundary, type PluginViewErrorBoundaryProps, type PluginViewFallbackProps, Seam, Slot, SlotItemErrorBoundary, useContributionOwners, useContributions, useKernelPlugins, useManagedPlugins, useOptionalWorkbench, useSlotCount, useWorkbench, WorkbenchProvider, } from "./ui-service";
