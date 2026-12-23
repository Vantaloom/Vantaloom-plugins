const SETTINGS_CACHE_KEY = "vtl.v3.settings.cache";
function resolveFirstPaint(raw, systemPrefersLight) {
  let cache = null;
  if (raw) {
    try {
      cache = JSON.parse(raw);
    } catch (_err) {
      cache = null;
    }
  }
  const record = cache !== null && typeof cache === "object" ? cache : null;
  const appearance = record && record.appearance !== null && typeof record.appearance === "object" ? record.appearance : null;
  const general = record && record.general !== null && typeof record.general === "object" ? record.general : null;
  const mode = appearance ? appearance.colorMode : null;
  const locale = general ? general.locale : null;
  return {
    theme: mode === "light" || mode === "dark" ? mode : systemPrefersLight ? "light" : "dark",
    lang: locale === "en" ? "en" : "zh-CN"
  };
}
const FIRST_PAINT_SCRIPT = `(function(){var p=(${resolveFirstPaint.toString()})(window.localStorage.getItem(${JSON.stringify(SETTINGS_CACHE_KEY)}),window.matchMedia("(prefers-color-scheme: light)").matches);var r=document.documentElement;r.classList.remove("dark","light");r.classList.add(p.theme);r.lang=p.lang})()`;
function documentLocale() {
  return typeof document !== "undefined" && document.documentElement.lang === "en" ? "en" : "zh";
}
export {
  FIRST_PAINT_SCRIPT,
  SETTINGS_CACHE_KEY,
  documentLocale,
  resolveFirstPaint
};
