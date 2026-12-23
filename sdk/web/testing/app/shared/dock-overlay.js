"use client";
import * as React from "react";
function useAnimateOnChange(key, ms) {
  const [prevKey, setPrevKey] = React.useState(key);
  const [active, setActive] = React.useState(false);
  const changed = prevKey !== key;
  if (changed) {
    setPrevKey(key);
    setActive(true);
  }
  React.useEffect(() => {
    if (!active) return;
    const timer = setTimeout(() => setActive(false), ms);
    return () => clearTimeout(timer);
  }, [active, key, ms]);
  return changed || active;
}
function useLaggedOverlay(cramped, peek, delayMs) {
  const [settled, setSettled] = React.useState(cramped);
  React.useEffect(() => {
    if (!cramped) {
      setSettled(false);
      return;
    }
    if (settled) return;
    const timer = setTimeout(() => setSettled(true), delayMs);
    return () => clearTimeout(timer);
  }, [cramped, settled, delayMs]);
  return cramped && (settled || peek);
}
function useJustTurnedOn(flag) {
  const prev = React.useRef(flag);
  const turnedOn = flag && !prev.current;
  React.useEffect(() => {
    prev.current = flag;
  });
  return turnedOn;
}
const EDITABLE = "input, textarea, select, [contenteditable='true'], [contenteditable='']";
const OPEN_POPUP = "[role='menu'][data-state='open'], [role='listbox'][data-state='open'], [role='dialog'][data-state='open'], [role='alertdialog'][data-state='open']";
function usePeekDismiss({
  active,
  surfaceRef,
  anchor,
  onDismiss,
  delayMs = 160
}) {
  const dismissRef = React.useRef(onDismiss);
  React.useEffect(() => {
    dismissRef.current = onDismiss;
  }, [onDismiss]);
  React.useEffect(() => {
    if (!active) return;
    let inside = true;
    let timer;
    const isInside = (target) => {
      if (!(target instanceof Element)) return false;
      if (surfaceRef.current?.contains(target)) return true;
      if (anchor && target.closest(`[data-peek-anchor~="${anchor}"]`)) return true;
      return Boolean(target.closest(OPEN_POPUP));
    };
    const held = () => {
      const focused = document.activeElement;
      if (focused instanceof HTMLElement && surfaceRef.current?.contains(focused) && focused.matches(EDITABLE)) {
        return true;
      }
      return Boolean(document.querySelector(OPEN_POPUP));
    };
    const cancel = () => {
      if (timer === void 0) return;
      clearTimeout(timer);
      timer = void 0;
    };
    const schedule = () => {
      if (timer !== void 0) return;
      timer = setTimeout(() => {
        timer = void 0;
        if (inside || held()) return;
        dismissRef.current();
      }, delayMs);
    };
    const onMove = (event) => {
      if (event.pointerType === "touch") return;
      inside = isInside(event.target);
      if (inside) cancel();
      else schedule();
    };
    const onFocusOut = () => {
      setTimeout(() => {
        if (!inside) schedule();
      }, 0);
    };
    const surface = surfaceRef.current;
    document.addEventListener("pointermove", onMove, true);
    surface?.addEventListener("focusout", onFocusOut);
    return () => {
      cancel();
      document.removeEventListener("pointermove", onMove, true);
      surface?.removeEventListener("focusout", onFocusOut);
    };
  }, [active, anchor, delayMs, surfaceRef]);
}
export {
  useAnimateOnChange,
  useJustTurnedOn,
  useLaggedOverlay,
  usePeekDismiss
};
