function errorDetail(err) {
  const raw = err?.rawMessage;
  if (typeof raw === "string") return raw;
  return err instanceof Error ? err.message : String(err);
}
export {
  errorDetail
};
