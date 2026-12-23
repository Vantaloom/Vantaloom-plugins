import { t } from "./i18n";
import { SHARED_NS } from "./i18n-messages";
function formatAgo(minutesAgo) {
  if (minutesAgo < 1) return t(SHARED_NS, "time.justNow");
  if (minutesAgo < 60) return t(SHARED_NS, "time.minutes", { n: minutesAgo });
  if (minutesAgo < 60 * 24) return t(SHARED_NS, "time.hours", { n: Math.floor(minutesAgo / 60) });
  return t(SHARED_NS, "time.days", { n: Math.floor(minutesAgo / (60 * 24)) });
}
function dateBucket(minutesAgo) {
  const now = /* @__PURE__ */ new Date();
  const at = new Date(now.getTime() - minutesAgo * 6e4);
  const startOfToday = new Date(
    now.getFullYear(),
    now.getMonth(),
    now.getDate()
  ).getTime();
  const day = 24 * 60 * 6e4;
  if (at.getTime() >= startOfToday) return t(SHARED_NS, "bucket.today");
  if (at.getTime() >= startOfToday - day) return t(SHARED_NS, "bucket.yesterday");
  if (at.getTime() >= startOfToday - 6 * day) return t(SHARED_NS, "bucket.thisWeek");
  return t(SHARED_NS, "bucket.earlier");
}
export {
  dateBucket,
  formatAgo
};
