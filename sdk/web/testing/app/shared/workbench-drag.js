"use client";
import * as React from "react";
const LONG_PRESS_MS = 420;
const LONG_PRESS_MOVE_TOLERANCE_PX = 6;
function isPointInRect(x, y, r, padX = 0, padY = 0) {
  return x >= r.left - padX && x <= r.left + r.width + padX && y >= r.top - padY && y <= r.top + r.height + padY;
}
function toRectBox(r) {
  return { left: r.left, top: r.top, width: r.width, height: r.height };
}
function computeMatchedCornerRadiiFromBoxes(rect, containerRect, borders, radii, tolerance = 2) {
  const near = (a, b) => Math.abs(a - b) <= tolerance;
  const atLeft = near(rect.left, containerRect.left + borders.left);
  const atRight = near(
    rect.left + rect.width,
    containerRect.left + containerRect.width - borders.right
  );
  const atTop = near(rect.top, containerRect.top + borders.top);
  const atBottom = near(
    rect.top + rect.height,
    containerRect.top + containerRect.height - borders.bottom
  );
  const corner = (hit, outer, border) => hit ? Math.max(0, Math.round((outer - border) * 10) / 10) : 0;
  const tl = corner(atLeft && atTop, radii.tl, Math.max(borders.left, borders.top));
  const tr = corner(atRight && atTop, radii.tr, Math.max(borders.right, borders.top));
  const br = corner(atRight && atBottom, radii.br, Math.max(borders.right, borders.bottom));
  const bl = corner(atLeft && atBottom, radii.bl, Math.max(borders.left, borders.bottom));
  return `${tl}px ${tr}px ${br}px ${bl}px`;
}
function measureMatchedStageRadii(rect, anchorEl) {
  if (typeof window === "undefined" || !anchorEl) return "0px";
  const card = anchorEl.closest("[data-stage-card]");
  if (!card) return "0px";
  const cRect = toRectBox(card.getBoundingClientRect());
  const cs = window.getComputedStyle(card);
  return computeMatchedCornerRadiiFromBoxes(
    rect,
    cRect,
    {
      top: parseFloat(cs.borderTopWidth) || 0,
      right: parseFloat(cs.borderRightWidth) || 0,
      bottom: parseFloat(cs.borderBottomWidth) || 0,
      left: parseFloat(cs.borderLeftWidth) || 0
    },
    {
      tl: parseFloat(cs.borderTopLeftRadius) || 0,
      tr: parseFloat(cs.borderTopRightRadius) || 0,
      br: parseFloat(cs.borderBottomRightRadius) || 0,
      bl: parseFloat(cs.borderBottomLeftRadius) || 0
    }
  );
}
function useStageMatchedRadius(active = true) {
  const ref = React.useRef(null);
  const [radius, setRadius] = React.useState("0px");
  React.useLayoutEffect(() => {
    if (!active) return;
    const el = ref.current;
    const card = el?.closest("[data-stage-card]");
    if (!el || !card) return;
    const measure = () => {
      setRadius(measureMatchedStageRadii(toRectBox(el.getBoundingClientRect()), el));
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    observer.observe(card);
    card.addEventListener("transitionend", measure);
    return () => {
      observer.disconnect();
      card.removeEventListener("transitionend", measure);
    };
  }, [active]);
  return { ref, radius };
}
export {
  LONG_PRESS_MOVE_TOLERANCE_PX,
  LONG_PRESS_MS,
  computeMatchedCornerRadiiFromBoxes,
  isPointInRect,
  measureMatchedStageRadii,
  toRectBox,
  useStageMatchedRadius
};
