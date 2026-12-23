function minimalTextChange(prev, next) {
  if (prev === next) return null;
  const limit = Math.min(prev.length, next.length);
  let start = 0;
  while (start < limit && prev.charCodeAt(start) === next.charCodeAt(start)) start++;
  if (start > 0 && isLowSurrogate(prev.charCodeAt(start)) && isHighSurrogate(prev.charCodeAt(start - 1))) start--;
  let endPrev = prev.length;
  let endNext = next.length;
  while (endPrev > start && endNext > start && prev.charCodeAt(endPrev - 1) === next.charCodeAt(endNext - 1)) {
    endPrev--;
    endNext--;
  }
  if (endPrev < prev.length && isLowSurrogate(prev.charCodeAt(endPrev)) && isHighSurrogate(prev.charCodeAt(endPrev - 1))) {
    endPrev++;
    endNext++;
  }
  return { from: start, to: endPrev, insert: next.slice(start, endNext) };
}
function isHighSurrogate(code) {
  return code >= 55296 && code <= 56319;
}
function isLowSurrogate(code) {
  return code >= 56320 && code <= 57343;
}
export {
  minimalTextChange
};
