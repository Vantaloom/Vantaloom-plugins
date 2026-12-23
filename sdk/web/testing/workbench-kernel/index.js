import { Context, Service } from "cordis";
import { useBackendTopic, useConnectionState } from "./backend-service";
import { ask } from "./notify";
import {
  COMPANION_DEFAULT_WIDTH,
  COMPANION_MIN_WIDTH,
  useShellState
} from "./shell/shell-service";
import {
  TABS_DEFAULT_RATIO,
  useTabGroup,
  useTabKinds,
  useTabsLayout
} from "./tabs/tabs-service";
import {
  KERNEL_TOPICS
} from "./transport/workbench-transport";
import {
  PluginViewErrorBoundary,
  Seam,
  Slot,
  SlotItemErrorBoundary,
  useContributionOwners,
  useContributions,
  useKernelPlugins,
  useManagedPlugins,
  useOptionalWorkbench,
  useSlotCount,
  useWorkbench,
  WorkbenchProvider
} from "./ui-service";
export {
  COMPANION_DEFAULT_WIDTH,
  COMPANION_MIN_WIDTH,
  Context,
  KERNEL_TOPICS,
  PluginViewErrorBoundary,
  Seam,
  Service,
  Slot,
  SlotItemErrorBoundary,
  TABS_DEFAULT_RATIO,
  WorkbenchProvider,
  ask,
  useBackendTopic,
  useConnectionState,
  useContributionOwners,
  useContributions,
  useKernelPlugins,
  useManagedPlugins,
  useOptionalWorkbench,
  useShellState,
  useSlotCount,
  useTabGroup,
  useTabKinds,
  useTabsLayout,
  useWorkbench
};
