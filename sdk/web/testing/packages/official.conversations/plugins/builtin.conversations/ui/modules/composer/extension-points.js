const COMPOSER_DROP_ATTR = "data-vtl-drop-composer";
const COMPOSER_DROP_TARGET_ID = "composer";
function isComposerDropHit(hit, composerId) {
  if (hit.targetId !== COMPOSER_DROP_TARGET_ID) return false;
  const data = hit.data;
  return Boolean(data && data.composerId === composerId);
}
export {
  COMPOSER_DROP_ATTR,
  COMPOSER_DROP_TARGET_ID,
  isComposerDropHit
};
