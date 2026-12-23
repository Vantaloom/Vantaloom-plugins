const collators = /* @__PURE__ */ new Map();
function collator(locale, options) {
  const key = `${locale}|${options ? JSON.stringify(options) : ""}`;
  let c = collators.get(key);
  if (!c) {
    c = new Intl.Collator(locale, options);
    collators.set(key, c);
  }
  return c;
}
function compareText(a, b, locale = "zh-CN", options) {
  return collator(locale, options).compare(a, b);
}
export {
  compareText
};
