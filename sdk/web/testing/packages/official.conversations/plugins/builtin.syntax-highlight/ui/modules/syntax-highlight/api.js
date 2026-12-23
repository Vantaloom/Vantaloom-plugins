import * as React from "react";
import { useManagedPlugins, useWorkbench } from "@vantaloom/workbench-kernel";
const SYNTAX_HIGHLIGHT_SERVICE = "syntaxHighlight";
const SYNTAX_HIGHLIGHT_SETTINGS_PAGE = "syntax-highlight";
function useSyntaxHighlightService() {
  const ctx = useWorkbench();
  const plugins = useManagedPlugins();
  return React.useMemo(() => ctx.syntaxHighlight, [ctx, plugins]);
}
function useSyntaxHighlightState() {
  const svc = useSyntaxHighlightService();
  const subscribe = React.useCallback(
    (listener) => svc ? svc.subscribe(listener) : () => {
    },
    [svc]
  );
  const get = React.useCallback(() => svc?.getState(), [svc]);
  return React.useSyncExternalStore(subscribe, get, get);
}
export {
  SYNTAX_HIGHLIGHT_SERVICE,
  SYNTAX_HIGHLIGHT_SETTINGS_PAGE,
  useSyntaxHighlightService,
  useSyntaxHighlightState
};
