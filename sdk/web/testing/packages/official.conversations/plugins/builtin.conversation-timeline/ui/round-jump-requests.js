const ROUND_JUMP_WAIT_MS = 1e4;
let pending = null;
const listeners = /* @__PURE__ */ new Set();
function requestRoundJump(conversationId, roundId, now = Date.now()) {
  pending = { conversationId, roundId, expiresAt: now + ROUND_JUMP_WAIT_MS };
  for (const listener of [...listeners]) listener();
}
function takeRoundJump(conversationId, now = Date.now()) {
  if (!pending) return null;
  if (now > pending.expiresAt) {
    pending = null;
    return null;
  }
  if (pending.conversationId !== conversationId) return null;
  const { roundId } = pending;
  pending = null;
  return roundId;
}
function subscribeRoundJumps(listener) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}
export {
  ROUND_JUMP_WAIT_MS,
  requestRoundJump,
  subscribeRoundJumps,
  takeRoundJump
};
