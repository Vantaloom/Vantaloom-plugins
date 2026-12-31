function conversationRuntimeId(record) {
  return record?.runtime?.trim() || "vantaloom";
}
function parseConversationLaunchSnapshot(raw) {
  const trimmed = (raw ?? "").trim();
  if (!trimmed || trimmed === "{}") return null;
  try {
    const parsed = JSON.parse(trimmed);
    if (!parsed || typeof parsed !== "object") return null;
    if (!parsed.version && !parsed.runtimeId && !parsed.trackMode && !parsed.launchAlias) {
      return null;
    }
    const rtId = conversationRuntimeId({ runtime: parsed.runtimeId });
    const track = parsed.trackMode === "official" || parsed.trackMode === "direct" || parsed.trackMode === "custom" ? parsed.trackMode : "custom";
    return {
      version: typeof parsed.version === "number" && parsed.version > 0 ? parsed.version : 1,
      capturedAtUnixMs: typeof parsed.capturedAtUnixMs === "number" ? parsed.capturedAtUnixMs : 0,
      sourceKind: parsed.sourceKind === "derived_agent" || parsed.sourceKind === "global_adapter" || parsed.sourceKind === "builtin_vantaloom" || parsed.sourceKind === "custom_client" ? parsed.sourceKind : rtId.includes("--") ? "derived_agent" : "global_adapter",
      runtimeId: rtId,
      baseRuntimeId: (parsed.baseRuntimeId || (rtId.includes("--") ? rtId.split("--")[0] : rtId)).trim(),
      adapterPluginId: parsed.adapterPluginId || void 0,
      sourceDisplayName: (parsed.sourceDisplayName || rtId).trim(),
      trackMode: track,
      executablePath: (parsed.executablePath ?? "").trim(),
      resolvedBinaryPath: parsed.resolvedBinaryPath?.trim() || void 0,
      launchAlias: (parsed.launchAlias ?? "").trim(),
      proxyId: (parsed.proxyId ?? "").trim(),
      preserveNativeToolsInGateway: typeof parsed.preserveNativeToolsInGateway === "boolean" ? parsed.preserveNativeToolsInGateway : true,
      directBaseUrl: "",
      // Ignore endpoints frozen by older versions.
      directOptions: track === "direct" && parsed.directOptions && typeof parsed.directOptions === "object" && !Array.isArray(parsed.directOptions) ? parsed.directOptions : void 0,
      permissionModeId: typeof parsed.permissionModeId === "string" && parsed.permissionModeId.trim() ? parsed.permissionModeId.trim() : void 0
    };
  } catch {
    return null;
  }
}
function serializeConversationLaunchSnapshot(snap) {
  return JSON.stringify({ ...snap, directBaseUrl: void 0 });
}
function computeConnectionPoolKey(runtimeId, trackMode) {
  return trackMode === "custom" ? "gateway" : `${trackMode}:${runtimeId}`;
}
function resolveRuntimeDefaultTrackMode(runtimeId, runtime, override, baseRuntime) {
  const builtinEngine = runtime?.kind === "builtin" || baseRuntime?.kind === "builtin";
  if (builtinEngine && !runtimeId.includes("--")) return "custom";
  const capSource = runtime?.supportsOfficialSubscription !== void 0 || runtime?.supportsDirectEndpoint !== void 0 ? runtime : baseRuntime ?? runtime;
  const supportsOfficial = builtinEngine ? false : capSource?.supportsOfficialSubscription ?? true;
  const supportsDirect = capSource?.supportsDirectEndpoint ?? capSource?.supportsGatewayOverride ?? true;
  const supportsGateway = capSource?.supportsGatewayOverride !== false;
  const preferred = override?.defaultTrackMode ?? runtime?.defaultTrackMode ?? baseRuntime?.defaultTrackMode;
  if (preferred === "official" && supportsOfficial) return "official";
  if (preferred === "direct" && supportsDirect) return "direct";
  if (preferred === "custom" && supportsGateway) return "custom";
  if (supportsOfficial) return "official";
  if (builtinEngine && supportsGateway) return "custom";
  if (supportsDirect) return "direct";
  return "custom";
}
export {
  computeConnectionPoolKey,
  conversationRuntimeId,
  parseConversationLaunchSnapshot,
  resolveRuntimeDefaultTrackMode,
  serializeConversationLaunchSnapshot
};
