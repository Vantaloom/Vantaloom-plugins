const CODE_EDITOR_PAD_Y_PX = 6;
const CODE_EDITOR_BORDER_PX = 1;
function normalizeRowBounds(minRows, maxRows) {
  const min = Number.isFinite(minRows) ? Math.max(1, Math.floor(minRows)) : 1;
  const max = Number.isFinite(maxRows) ? Math.max(min, Math.floor(maxRows)) : min;
  return { min, max };
}
function codeEditorRows({ visualLines, minRows, maxRows, heldRows }) {
  const { min, max } = normalizeRowBounds(minRows, maxRows);
  const lines = visualLines !== null && Number.isFinite(visualLines) ? Math.max(1, Math.round(visualLines)) : min;
  const target = Math.min(max, Math.max(min, lines));
  if (heldRows === null || !Number.isFinite(heldRows)) return target;
  return Math.min(max, Math.max(target, Math.floor(heldRows)));
}
function logicalLineCount(text) {
  let lines = 1;
  for (let i = 0; i < text.length; i++) {
    const code = text.charCodeAt(i);
    if (code === 10) lines++;
    else if (code === 13) {
      lines++;
      if (text.charCodeAt(i + 1) === 10) i++;
    }
  }
  return lines;
}
function visualLineCount({
  contentHeight,
  paddingTop,
  paddingBottom,
  lineHeight
}) {
  if (!(lineHeight > 0) || !Number.isFinite(contentHeight)) return null;
  return Math.max(1, Math.round((contentHeight - paddingTop - paddingBottom) / lineHeight));
}
function codeEditorHeight(rows) {
  const extra = CODE_EDITOR_PAD_Y_PX * 2 + CODE_EDITOR_BORDER_PX * 2;
  return `calc(${rows} * var(--line-height-code, 1.25rem) + ${extra}px)`;
}
export {
  CODE_EDITOR_BORDER_PX,
  CODE_EDITOR_PAD_Y_PX,
  codeEditorHeight,
  codeEditorRows,
  logicalLineCount,
  normalizeRowBounds,
  visualLineCount
};
