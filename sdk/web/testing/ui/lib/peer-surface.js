const PEER_SURFACE_ATTR = "data-vtl-peer-surface";
function isInsidePeerSurface(target) {
  return typeof Element !== "undefined" && target instanceof Element && target.closest(`[${PEER_SURFACE_ATTR}]`) != null;
}
function keepOpenOnPeerSurface(handler) {
  return (event) => {
    handler?.(event);
    if (!event.defaultPrevented && isInsidePeerSurface(event.target)) {
      event.preventDefault();
    }
  };
}
export {
  PEER_SURFACE_ATTR,
  isInsidePeerSurface,
  keepOpenOnPeerSurface
};
