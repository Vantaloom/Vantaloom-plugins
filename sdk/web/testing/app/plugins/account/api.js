"use client";
import * as React from "react";
import { useManagedPlugins, useWorkbench } from "@vantaloom/workbench-kernel";
const ACCOUNT_SERVICE = "account";
const ACCOUNT_SETTINGS_PAGES = {
  account: "account",
  subscription: "subscription"
};
function useAccountService() {
  const ctx = useWorkbench();
  const plugins = useManagedPlugins();
  return React.useMemo(() => ctx.get(ACCOUNT_SERVICE), [ctx, plugins]);
}
function useAccountState() {
  const svc = useAccountService();
  const subscribe = React.useCallback((listener) => svc.subscribe(listener), [svc]);
  const getState = React.useCallback(() => svc.getState(), [svc]);
  return React.useSyncExternalStore(subscribe, getState, getState);
}
export {
  ACCOUNT_SERVICE,
  ACCOUNT_SETTINGS_PAGES,
  useAccountService,
  useAccountState
};
