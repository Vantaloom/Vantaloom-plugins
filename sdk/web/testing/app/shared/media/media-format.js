function formatBytes(bytes) {
  if (!Number.isFinite(bytes) || bytes < 0) return "";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  return `${(bytes / 1024 / 1024 / 1024).toFixed(1)} GB`;
}
function mediaFormatLabel(name, mime) {
  const base = name.split(/[\\/]/).pop() ?? name;
  const clean = base.split(/[?#]/, 1)[0] ?? base;
  const dot = clean.lastIndexOf(".");
  if (dot > 0 && clean.length - dot <= 6) return clean.slice(dot + 1).toUpperCase();
  const subtype = mime?.split("/")[1]?.split(";")[0]?.trim();
  return subtype ? subtype.replace(/^x-/, "").toUpperCase() : "";
}
const SIZELESS_SVG_WIDTH = 480;
function absoluteLength(value) {
  if (!value) return void 0;
  const match = /^\s*([0-9]*\.?[0-9]+)\s*(px)?\s*$/i.exec(value);
  if (!match) return void 0;
  const number = Number(match[1]);
  return number > 0 ? number : void 0;
}
function attribute(tag, name) {
  const match = new RegExp(`\\s${name}\\s*=\\s*(?:"([^"]*)"|'([^']*)')`, "i").exec(tag);
  return match ? match[1] ?? match[2] : void 0;
}
function svgIntrinsicSize(text) {
  const open = /<svg\b[^>]*>/i.exec(text)?.[0];
  if (!open) return void 0;
  const width = absoluteLength(attribute(open, "width"));
  const height = absoluteLength(attribute(open, "height"));
  const box = attribute(open, "viewBox")?.trim().split(/[\s,]+/).map(Number);
  const aspect = box && box.length === 4 && box[2] > 0 && box[3] > 0 ? box[2] / box[3] : void 0;
  if (width && height) return { width, height };
  if (width && aspect) return { width, height: width / aspect };
  if (height && aspect) return { width: height * aspect, height };
  if (aspect) return { width: SIZELESS_SVG_WIDTH, height: SIZELESS_SVG_WIDTH / aspect };
  return void 0;
}
export {
  SIZELESS_SVG_WIDTH,
  formatBytes,
  mediaFormatLabel,
  svgIntrinsicSize
};
