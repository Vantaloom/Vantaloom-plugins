const COMPANION_DEFAULT_WIDTH = 390;
const COMPANION_MIN_WIDTH = 320;
const SHELL_STORE_KEY = "vtl:desktop-shell";
function readDocumentTheme() {
  if (typeof document === "undefined") return "dark";
  return document.documentElement.classList.contains("light") ? "light" : "dark";
}
function readWailsShellCtl() {
  if (typeof window === "undefined") return { isShell: false, ctl: null };
  try {
    const qs = new URLSearchParams(window.location.search);
    if (qs.get("vtlshell") === "1") {
      const port = Number(qs.get("vtlport") ?? "");
      const token = qs.get("vtltoken") ?? "";
      const ctl = Number.isFinite(port) && port > 0 && token ? { port, token } : null;
      window.sessionStorage.setItem(
        SHELL_STORE_KEY,
        JSON.stringify(ctl ?? { port: 0, token: "" })
      );
      return { isShell: true, ctl };
    }
    const stored = window.sessionStorage.getItem(SHELL_STORE_KEY);
    if (stored) {
      const parsed = JSON.parse(stored);
      const ctl = typeof parsed.port === "number" && parsed.port > 0 && parsed.token ? { port: parsed.port, token: parsed.token } : null;
      return { isShell: true, ctl };
    }
  } catch {
  }
  return { isShell: false, ctl: null };
}
function syncDocumentThemeClass(theme) {
  if (typeof document === "undefined") return;
  const root = document.documentElement;
  root.classList.toggle("dark", theme === "dark");
  root.classList.toggle("light", theme === "light");
  if (typeof window !== "undefined" && window.parent !== window && readWailsShellCtl().isShell) {
    window.parent.postMessage({ type: "vtl:theme", theme }, "*");
  }
}
function dispatchNativeWindowAction(op, onNativeFailure) {
  const shell = readWailsShellCtl();
  if (!shell.isShell) return false;
  if (op === "drag" && typeof window !== "undefined" && window.parent !== window) {
    window.parent.postMessage({ type: "vtl:drag" }, "*");
    return true;
  }
  if (shell.ctl) {
    const sep = op.includes("?") ? "&" : "?";
    void fetch(`http://127.0.0.1:${shell.ctl.port}/${op}${sep}t=${shell.ctl.token}`).catch((err) => {
      onNativeFailure?.(err);
    });
    return true;
  }
  return false;
}
export {
  COMPANION_DEFAULT_WIDTH,
  COMPANION_MIN_WIDTH,
  dispatchNativeWindowAction,
  readDocumentTheme,
  readWailsShellCtl,
  syncDocumentThemeClass
};
