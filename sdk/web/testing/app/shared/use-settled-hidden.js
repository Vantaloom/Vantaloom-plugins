"use client";
import * as React from "react";
function useSettledHidden(hidden, delayMs) {
  const [settled, setSettled] = React.useState(hidden);
  React.useEffect(() => {
    if (!hidden) {
      setSettled(false);
      return;
    }
    const timer = window.setTimeout(() => setSettled(true), delayMs);
    return () => window.clearTimeout(timer);
  }, [hidden, delayMs]);
  return hidden && settled;
}
export {
  useSettledHidden
};
