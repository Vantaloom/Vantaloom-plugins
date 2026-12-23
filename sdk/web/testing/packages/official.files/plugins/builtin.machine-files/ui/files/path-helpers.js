import { t } from "@vantaloom/plugin-sdk/shared/i18n";
import { NS } from "./i18n";
function pathSegments(separator, path, rootLabel) {
  if (separator === "\\") {
    if (!path) return [];
    const parts2 = path.split("\\").filter(Boolean);
    const out2 = [];
    let current2 = "";
    for (const [index, part] of parts2.entries()) {
      current2 = index === 0 ? `${part}\\` : `${current2}${current2.endsWith("\\") ? "" : "\\"}${part}`;
      out2.push({ label: index === 0 ? t(NS, "drive.local", { drive: part }) : part, path: current2 });
    }
    return out2;
  }
  const parts = path.split("/").filter(Boolean);
  const out = [{ label: rootLabel, path: "/" }];
  let current = "";
  for (const part of parts) {
    current = `${current}/${part}`;
    out.push({ label: part, path: current });
  }
  return out;
}
function parentPath(separator, path) {
  if (separator === "\\") {
    if (!path) return null;
    if (/^[A-Za-z]:\\?$/.test(path)) return "";
    const index2 = path.lastIndexOf("\\");
    const parent = path.slice(0, index2);
    return /^[A-Za-z]:$/.test(parent) ? `${parent}\\` : parent;
  }
  if (path === "/") return null;
  const index = path.lastIndexOf("/");
  return index <= 0 ? "/" : path.slice(0, index);
}
function joinPath(separator, dir, name) {
  if (!dir) return separator === "\\" ? `${name}\\` : `/${name}`;
  return dir.endsWith(separator) ? `${dir}${name}` : `${dir}${separator}${name}`;
}
function baseNameOf(separator, path, rootLabel) {
  if (separator === "\\" && /^[A-Za-z]:\\?$/.test(path)) return t(NS, "drive.local", { drive: path.slice(0, 2) });
  if (!path || path === "/") return rootLabel;
  return path.split(separator).filter(Boolean).pop() ?? path;
}
function formatSize(size) {
  if (size === void 0) return "";
  if (size < 1024) return t(NS, "size.bytes", { n: size });
  const kb = Math.ceil(size / 1024);
  return kb < 1024 * 10 ? `${kb.toLocaleString("zh-CN")} KB` : `${(size / 1024 / 1024).toFixed(1)} MB`;
}
function formatModified(time) {
  if (time === void 0) return "";
  const date = new Date(time);
  return `${date.getFullYear()}/${date.getMonth() + 1}/${date.getDate()} ${date.getHours()}:${String(date.getMinutes()).padStart(2, "0")}`;
}
export {
  baseNameOf,
  formatModified,
  formatSize,
  joinPath,
  parentPath,
  pathSegments
};
