function parseNumberText(text, { min = -Infinity, max = Infinity, allowDecimal, allowEmpty }) {
  const plain = text.normalize("NFKC").replace("。", ".").trim();
  if (plain === "") return allowEmpty ? null : NaN;
  if (!/^[+-]?(\d+\.?\d*|\.\d+)$/.test(plain)) return NaN;
  const value = Number(plain);
  return value < min || value > max || !allowDecimal && !Number.isInteger(value) ? NaN : value;
}
function formatNumberText(value, minDigits = 1) {
  return value === null || Number.isNaN(value) ? "" : String(value).padStart(minDigits, "0");
}
const decimals = (value) => String(value).split(".")[1]?.length ?? 0;
function stepNumber(text, delta, { min = -Infinity, max = Infinity }) {
  const from = parseNumberText(text, { allowDecimal: true });
  const next = from === null || Number.isNaN(from) ? 0 : Number((from + delta).toFixed(Math.max(decimals(from), decimals(delta))));
  return Math.min(max, Math.max(min, next));
}
export {
  formatNumberText,
  parseNumberText,
  stepNumber
};
