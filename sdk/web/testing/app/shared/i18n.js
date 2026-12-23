"use client";
import * as React from "react";
import { documentLocale } from "./first-paint";
let currentLocale = documentLocale();
let version = 0;
const listeners = /* @__PURE__ */ new Set();
const localeListeners = /* @__PURE__ */ new Set();
const registry = /* @__PURE__ */ new Map();
let reverseEnCache = null;
function topEntry(map, key) {
  const stack = map.get(key);
  return stack && stack.length > 0 ? stack[stack.length - 1] : void 0;
}
function notify() {
  version += 1;
  reverseEnCache = null;
  for (const listener of listeners) listener();
}
function subscribe(listener) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}
function subscribeLocale(listener) {
  localeListeners.add(listener);
  return () => localeListeners.delete(listener);
}
function getVersion() {
  return version;
}
function getReverseEnMap() {
  if (reverseEnCache) return reverseEnCache;
  const map = /* @__PURE__ */ new Map();
  for (const stack of registry.values()) {
    for (let i = stack.length - 1; i >= 0; i -= 1) {
      const entry = stack[i];
      const { zh, en } = entry.bundle;
      if (!en) continue;
      for (const [key, zhText] of Object.entries(zh)) {
        const enText = en[key];
        if (!enText || !zhText || zhText.includes("{")) continue;
        if (!map.has(zhText)) map.set(zhText, enText);
      }
    }
  }
  reverseEnCache = map;
  return map;
}
function getLocale() {
  return currentLocale;
}
function setLocale(next) {
  if (next !== "zh" && next !== "en") return;
  if (typeof document !== "undefined") {
    document.documentElement.lang = next === "en" ? "en" : "zh-CN";
  }
  if (currentLocale === next) return;
  currentLocale = next;
  notify();
  for (const listener of [...localeListeners]) listener();
}
function registerMessages(ns, bundle) {
  const entry = { ns, bundle };
  const nsStack = registry.get(ns) ?? [];
  nsStack.push(entry);
  registry.set(ns, nsStack);
  notify();
  return () => {
    const curNs = registry.get(ns);
    if (curNs) {
      const idx = curNs.lastIndexOf(entry);
      if (idx >= 0) curNs.splice(idx, 1);
      if (curNs.length === 0) registry.delete(ns);
    }
    notify();
  };
}
function parsePluralBlocks(body) {
  const blocks = {};
  let i = 0;
  const len = body.length;
  while (i < len) {
    while (i < len && /\s/.test(body[i])) i += 1;
    const keyStart = i;
    while (i < len && !/\s|\{/.test(body[i])) i += 1;
    const selector = body.slice(keyStart, i).trim();
    while (i < len && /\s/.test(body[i])) i += 1;
    if (!selector || body[i] !== "{") break;
    i += 1;
    let depth = 1;
    const valStart = i;
    while (i < len && depth > 0) {
      if (body[i] === "{") depth += 1;
      else if (body[i] === "}") depth -= 1;
      i += 1;
    }
    blocks[selector] = body.slice(valStart, i - 1);
  }
  return blocks;
}
function formatPlurals(template, params) {
  let out = "";
  let i = 0;
  while (i < template.length) {
    const start = template.indexOf("{", i);
    if (start < 0) {
      out += template.slice(i);
      break;
    }
    out += template.slice(i, start);
    let depth = 1;
    let j = start + 1;
    while (j < template.length && depth > 0) {
      if (template[j] === "{") depth += 1;
      else if (template[j] === "}") depth -= 1;
      j += 1;
    }
    if (depth !== 0) {
      out += template.slice(start);
      break;
    }
    const expr = template.slice(start + 1, j - 1);
    const pluralMatch = /^([a-zA-Z0-9_]+)\s*,\s*plural\s*,\s*([\s\S]+)$/.exec(expr);
    if (pluralMatch) {
      const varName = pluralMatch[1];
      const rawVal = Number(params[varName] ?? 0);
      const blocks = parsePluralBlocks(pluralMatch[2]);
      const exactKey = `=${rawVal}`;
      const chosen = blocks[exactKey] ?? (rawVal === 1 ? blocks.one : void 0) ?? blocks.other ?? "";
      out += formatTemplate(chosen.replace(/#/g, String(rawVal)), params);
    } else {
      const key = expr.trim();
      if (key in params) out += String(params[key]);
      else out += `{${expr}}`;
    }
    i = j;
  }
  return out;
}
function formatTemplate(template, params) {
  if (!params) return template;
  if (!template.includes("{")) return template;
  return formatPlurals(template, params);
}
function t(ns, key, params) {
  const entry = topEntry(registry, ns);
  if (!entry) return key;
  const raw = currentLocale === "en" ? entry.bundle.en?.[key] ?? entry.bundle.zh[key] : entry.bundle.zh[key];
  if (raw === void 0) return key;
  return formatTemplate(raw, params);
}
function tLabel(raw, preferredNs) {
  if (typeof raw === "function") {
    try {
      return raw();
    } catch (error) {
      console.error("[workbench] the name of a plugin's entry failed", error);
      return "";
    }
  }
  if (!raw || currentLocale === "zh") return raw;
  if (preferredNs) {
    const entry = topEntry(registry, preferredNs);
    if (entry?.bundle.en) {
      for (const [key, zh] of Object.entries(entry.bundle.zh)) {
        if (zh === raw) {
          const en = entry.bundle.en[key];
          if (en) return en;
        }
      }
    }
  }
  return getReverseEnMap().get(raw) ?? raw;
}
function useLocale() {
  React.useSyncExternalStore(subscribe, getVersion, () => 0);
  return currentLocale;
}
function useT(ns) {
  const ver = React.useSyncExternalStore(subscribe, getVersion, () => 0);
  return React.useCallback(
    (key, params) => {
      void ver;
      return t(ns, key, params);
    },
    [ns, ver]
  );
}
function useTranslateLabel() {
  const ver = React.useSyncExternalStore(subscribe, getVersion, () => 0);
  return React.useCallback(
    (raw, preferredNs) => {
      void ver;
      return tLabel(raw, preferredNs);
    },
    [ver]
  );
}
export {
  getLocale,
  registerMessages,
  setLocale,
  subscribeLocale,
  t,
  tLabel,
  useLocale,
  useT,
  useTranslateLabel
};
