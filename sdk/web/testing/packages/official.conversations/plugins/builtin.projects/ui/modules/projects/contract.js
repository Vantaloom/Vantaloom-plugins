const EMPTY_TEMPLATE = Object.freeze({
  workspaceRoots: [],
  modelsSet: false,
  allowedModelIds: [],
  subagentModelIds: [],
  subagentInheritDisabled: false,
  machineId: "",
  accessibleMachineIds: []
});
function safeDecodePathPart(part) {
  try {
    return decodeURIComponent(part);
  } catch {
    return part;
  }
}
function normalizeRemoteNativePath(rawPath) {
  if (!rawPath) return "/";
  const stripped = rawPath.replace(/^\/+/, "");
  if (/^[A-Za-z]:/.test(stripped)) {
    return stripped.length === 2 ? `${stripped}\\` : stripped;
  }
  if (rawPath.startsWith("\\\\") || rawPath.startsWith("/")) {
    return rawPath;
  }
  return `/${rawPath}`;
}
function formatMachineWorkspaceUri(nodeId, nativePath) {
  const cleanNode = nodeId.trim();
  const p = nativePath.trim();
  if (!p) return "";
  if (!cleanNode || cleanNode === "local") return p;
  const rel = p.startsWith("/") ? p.slice(1) : p;
  return `machine://${cleanNode}/${rel}`;
}
function parseMachineWorkspaceUri(raw) {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  const lower = trimmed.toLowerCase();
  let rest = null;
  if (lower.startsWith("machine://")) {
    rest = trimmed.slice("machine://".length);
  } else if (lower.startsWith("vantaloom://") && !lower.startsWith("vantaloom://sessions/") && !lower.startsWith("vantaloom://machines/")) {
    rest = trimmed.slice("vantaloom://".length);
  }
  if (rest === null) {
    return { isRemote: false, nodeId: "local", path: trimmed };
  }
  const slash = rest.indexOf("/");
  const rawHost = slash < 0 ? rest : rest.slice(0, slash);
  const rawPath = slash < 0 ? "" : rest.slice(slash + 1);
  const decodedHost = (safeDecodePathPart(rawHost) || rawHost).trim() || "local";
  const nativePath = normalizeRemoteNativePath(safeDecodePathPart(rawPath));
  if (decodedHost === "local") {
    return { isRemote: false, nodeId: "local", path: nativePath };
  }
  return { isRemote: true, nodeId: decodedHost, path: nativePath };
}
export {
  EMPTY_TEMPLATE,
  formatMachineWorkspaceUri,
  parseMachineWorkspaceUri
};
