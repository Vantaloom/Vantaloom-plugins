function restoredPermissionMode(options, applied) {
  const picked = options?.permissionModeId?.trim();
  if (picked && (options?.permissionModePicked || picked !== "auto")) return picked;
  return applied?.trim() || picked || "";
}
export {
  restoredPermissionMode
};
