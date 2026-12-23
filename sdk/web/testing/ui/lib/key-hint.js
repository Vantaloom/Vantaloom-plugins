const MODS = "(?:Ctrl|Cmd|Command|Shift|Alt|Option|Win|Meta|⌘|⇧|⌥|⌃)";
const MOD_ALT = `${MODS}(?:\\s*\\/\\s*${MODS})*`;
const NAMED = "(?:Enter|Return|Esc|Tab|Space|Backspace|Delete|Del|PgUp|PgDn|Home|End|Insert|F1[0-2]|F[1-9]|↑↓|←→|↑|↓|←|→|⌫|⌦|⏎|↵|⇥|⎋)";
const SINGLE = "[A-Z0-9`=,.;'\\[\\]\\\\-]";
const KEY = `(?:${NAMED}|${SINGLE})`;
const SEP = "(?:\\s*\\+\\s*| )";
const COMBO = [
  `${MOD_ALT}(?:${SEP}${MOD_ALT})*${SEP}${KEY}`,
  `[⌘⇧⌥⌃]+${KEY}`,
  MOD_ALT,
  NAMED
].join("|");
const COMBO_IN_TEXT = new RegExp(
  `(^|[^A-Za-z0-9])(${COMBO})(?![A-Za-z0-9])`,
  "g"
);
const KEY_TOKEN = new RegExp(`${MOD_ALT}|${NAMED}|${SINGLE}`, "g");
const MAC_ALTERNATIVE = /^(?:⌘|⌥|Cmd|Command|Option)$/;
const HINT_SEPARATOR = /^[\s/+、·,，或]*$|^\s*or\s*$/;
const SHORTCUT_LABEL_CHARS = /^[\x20-\x7e⌘⇧⌥⌃↑↓←→⌫⌦⏎↵⇥⎋]+$/;
function resolveKeyAlternatives(key, mac) {
  if (!key.includes("/") || key.length < 3) return key;
  const options = key.split("/").map((part) => part.trim());
  if (options.length !== 2 || options.some((part) => !part)) return key;
  const macOption = options.find((part) => MAC_ALTERNATIVE.test(part));
  if (!macOption) return key;
  return mac ? macOption : options.find((part) => part !== macOption) ?? key;
}
function splitKeyCombo(combo) {
  const keys = [];
  let rest = combo;
  for (const match of combo.matchAll(KEY_TOKEN)) {
    keys.push(match[0]);
    rest = rest.replace(match[0], "");
  }
  return keys.length > 0 && /^[\s+]*$/.test(rest) ? keys : null;
}
function segmentKeyHint(text) {
  const segments = [];
  let cursor = 0;
  for (const match of text.matchAll(COMBO_IN_TEXT)) {
    const start = (match.index ?? 0) + (match[1]?.length ?? 0);
    const combo = match[2] ?? "";
    if (start > cursor) segments.push({ text: text.slice(cursor, start) });
    segments.push({ combo });
    cursor = start + combo.length;
  }
  if (cursor < text.length) segments.push({ text: text.slice(cursor) });
  return segments;
}
function isKeyHint(text) {
  const segments = segmentKeyHint(text);
  return segments.some((segment) => "combo" in segment) && segments.every(
    (segment) => "combo" in segment || HINT_SEPARATOR.test(segment.text)
  );
}
function shortcutLabelKind(text) {
  const trimmed = text.trim();
  if (!trimmed) return "text";
  if (SHORTCUT_LABEL_CHARS.test(trimmed)) return "combo";
  return isKeyHint(trimmed) ? "hint" : "text";
}
function splitTooltipShortcut(text) {
  const match = text.match(/^(.*?)\s*[（(]([^（）()]+)[)）]$/);
  if (!match) return null;
  const label = (match[1] ?? "").trim();
  const keys = (match[2] ?? "").trim();
  if (!label || !isKeyHint(keys)) return null;
  return { label, keys };
}
export {
  isKeyHint,
  resolveKeyAlternatives,
  segmentKeyHint,
  shortcutLabelKind,
  splitKeyCombo,
  splitTooltipShortcut
};
