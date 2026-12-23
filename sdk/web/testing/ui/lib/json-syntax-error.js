const WS = /* @__PURE__ */ new Set([32, 9, 10, 13]);
function isDigit(code) {
  return code >= 48 && code <= 57;
}
function isHex(code) {
  return isDigit(code) || code >= 65 && code <= 70 || code >= 97 && code <= 102;
}
function jsonSyntaxErrorAt(text) {
  const n = text.length;
  let i = 0;
  const stack = [];
  let expect = "value";
  const skipWhitespace = () => {
    while (i < n && WS.has(text.charCodeAt(i))) i++;
  };
  skipWhitespace();
  if (i === n) return null;
  const scanString = () => {
    i++;
    while (i < n) {
      const code = text.charCodeAt(i);
      if (code === 34) {
        i++;
        return true;
      }
      if (code < 32) return false;
      if (code === 92) {
        const esc = text.charCodeAt(i + 1);
        if (esc === 117) {
          for (let k = 2; k < 6; k++) {
            if (!isHex(text.charCodeAt(i + k))) {
              i = Math.min(i + k, n);
              return false;
            }
          }
          i += 6;
          continue;
        }
        if (esc === 34 || esc === 92 || esc === 47 || esc === 98 || esc === 102 || esc === 110 || esc === 114 || esc === 116) {
          i += 2;
          continue;
        }
        i = Math.min(i + 1, n);
        return false;
      }
      i++;
    }
    return false;
  };
  const scanNumber = () => {
    if (text.charCodeAt(i) === 45) i++;
    if (text.charCodeAt(i) === 48) i++;
    else if (isDigit(text.charCodeAt(i))) while (isDigit(text.charCodeAt(i))) i++;
    else return false;
    if (text.charCodeAt(i) === 46) {
      i++;
      if (!isDigit(text.charCodeAt(i))) return false;
      while (isDigit(text.charCodeAt(i))) i++;
    }
    const e = text.charCodeAt(i);
    if (e === 101 || e === 69) {
      i++;
      const sign = text.charCodeAt(i);
      if (sign === 43 || sign === 45) i++;
      if (!isDigit(text.charCodeAt(i))) return false;
      while (isDigit(text.charCodeAt(i))) i++;
    }
    return true;
  };
  const scanScalar = () => {
    const code = text.charCodeAt(i);
    if (code === 34) return scanString();
    if (code === 45 || isDigit(code)) return scanNumber();
    for (const literal of ["true", "false", "null"]) {
      if (text.startsWith(literal, i)) {
        i += literal.length;
        return true;
      }
    }
    return false;
  };
  for (; ; ) {
    skipWhitespace();
    if (expect === "after") {
      const top = stack[stack.length - 1];
      if (top === void 0) return i < n ? i : null;
      if (i >= n) return n;
      const ch2 = text[i];
      if (ch2 === ",") {
        i++;
        expect = top === "object" ? "key" : "value";
        continue;
      }
      if (top === "object" && ch2 === "}" || top === "array" && ch2 === "]") {
        stack.pop();
        i++;
        continue;
      }
      return i;
    }
    if (i >= n) return n;
    const ch = text[i];
    if (expect === "key" || expect === "keyOrClose") {
      if (expect === "keyOrClose" && ch === "}") {
        stack.pop();
        i++;
        expect = "after";
        continue;
      }
      if (ch !== '"' || !scanString()) return Math.min(i, n);
      skipWhitespace();
      if (text[i] !== ":") return Math.min(i, n);
      i++;
      expect = "value";
      continue;
    }
    if (expect === "valueOrClose" && ch === "]") {
      stack.pop();
      i++;
      expect = "after";
      continue;
    }
    if (ch === "{") {
      stack.push("object");
      i++;
      expect = "keyOrClose";
      continue;
    }
    if (ch === "[") {
      stack.push("array");
      i++;
      expect = "valueOrClose";
      continue;
    }
    if (!scanScalar()) return Math.min(i, n);
    expect = "after";
  }
}
function errorMarkRange(text, offset) {
  const width = (at2) => {
    const code = text.charCodeAt(at2);
    return code >= 55296 && code <= 56319 && at2 + 1 < text.length ? 2 : 1;
  };
  let at = Math.max(0, Math.min(offset, text.length));
  if (at < text.length && !WS.has(text.charCodeAt(at))) return { from: at, to: at + width(at) };
  at = Math.min(at, text.length) - 1;
  while (at >= 0 && WS.has(text.charCodeAt(at))) at--;
  if (at < 0) return null;
  if (at > 0) {
    const code = text.charCodeAt(at);
    if (code >= 56320 && code <= 57343) at--;
  }
  return { from: at, to: at + width(at) };
}
export {
  errorMarkRange,
  jsonSyntaxErrorAt
};
