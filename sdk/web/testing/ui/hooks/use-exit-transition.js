"use client";
import * as React from "react";
function useExitTransition(open, exitMs = 150) {
  return useExitTransitionWithEnd(open, exitMs).phase;
}
function useExitTransitionWithEnd(open, exitMs = 150, fallbackMs = exitMs * 3) {
  const [phase, setPhase] = React.useState(
    open ? "open" : "closed"
  );
  const [prevOpen, setPrevOpen] = React.useState(open);
  if (open !== prevOpen) {
    setPrevOpen(open);
    setPhase(open ? "open" : phase === "closed" ? "closed" : "exiting");
  }
  React.useEffect(() => {
    if (phase !== "exiting") return;
    const reduced = typeof window !== "undefined" && typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    const delay = reduced ? 0 : Math.max(0, fallbackMs);
    const timer = window.setTimeout(() => setPhase("closed"), delay);
    return () => window.clearTimeout(timer);
  }, [phase, fallbackMs]);
  const finish = React.useCallback(() => {
    setPhase((current) => current === "exiting" ? "closed" : current);
  }, []);
  return { phase, finish };
}
export {
  useExitTransition,
  useExitTransitionWithEnd
};
