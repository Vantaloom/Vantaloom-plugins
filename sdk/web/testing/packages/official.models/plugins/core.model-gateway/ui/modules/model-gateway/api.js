import * as React from "react";
import { useManagedPlugins, useWorkbench } from "@vantaloom/workbench-kernel";
const MODEL_GATEWAY_SERVICE = "modelGateway";
function useModelGateway(nodeId) {
  const ctx = useWorkbench();
  const plugins = useManagedPlugins();
  return React.useMemo(
    () => nodeId ? ctx.modelGateway.forNode(nodeId) : ctx.modelGateway,
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [ctx, plugins, nodeId]
  );
}
function useModelGatewayValue(select, nodeId) {
  const service = useModelGateway(nodeId);
  const subscribe = React.useCallback((listener) => service.subscribe(listener), [service]);
  const get = React.useCallback(() => select(service), [select, service]);
  return React.useSyncExternalStore(subscribe, get, get);
}
export {
  MODEL_GATEWAY_SERVICE,
  useModelGateway,
  useModelGatewayValue
};
