const ACP_AGENT_KINDS = "acp.agent-kinds";
function resolveAcpBaseRuntimeId(runtimeId, baseRuntimeId, overrideBaseRuntimeId) {
  const explicit = (baseRuntimeId || overrideBaseRuntimeId || "").trim().toLowerCase();
  if (explicit) return explicit;
  const raw = (runtimeId ?? "").trim().toLowerCase();
  if (!raw) return "";
  return raw.includes("--") ? raw.split("--")[0] : raw;
}
function pickAcpAgentKind(entries, runtimeOrBaseId, explicitBaseId) {
  const base = resolveAcpBaseRuntimeId(runtimeOrBaseId, explicitBaseId);
  if (!base) return void 0;
  let hit;
  for (const entry of entries) {
    if (entry.runtimeId.toLowerCase() === base) {
      hit = entry;
    }
  }
  return hit;
}
export {
  ACP_AGENT_KINDS,
  pickAcpAgentKind,
  resolveAcpBaseRuntimeId
};
