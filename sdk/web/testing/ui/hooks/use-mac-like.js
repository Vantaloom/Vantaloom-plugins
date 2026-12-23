import * as React from "react";
const subscribeNever = () => () => {
};
const readMacLike = () => typeof navigator !== "undefined" && /Mac|iPhone|iPad/i.test(navigator.platform || navigator.userAgent);
function useMacLike() {
  return React.useSyncExternalStore(subscribeNever, readMacLike, () => false);
}
export {
  useMacLike
};
