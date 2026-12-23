import { ask } from "@vantaloom/workbench-kernel";
const DRAG_SERVICE = "drag";
const DROP_TARGETS = "drag-drop.targets";
const FOLDER_TREE_DRAG_ATTRS = {
  sidebar: "data-vtl-drag-sidebar",
  rowId: "data-vtl-drag-row",
  rowKind: "data-vtl-drag-row-kind",
  rowSection: "data-vtl-drag-section",
  rowFolder: "data-vtl-drag-parent-folder",
  folderBox: "data-vtl-drop-folder-box",
  folderHeader: "data-vtl-drop-folder",
  folderName: "data-vtl-drop-folder-name"
};
function folderTreeTargetId(scope) {
  return `folder-tree:${scope}`;
}
function asFolderTreeDrop(hit, scope) {
  if (!hit.targetId.startsWith("folder-tree:")) return null;
  const data = hit.data;
  if (!data || typeof data !== "object" || !("kind" in data)) return null;
  if (scope !== void 0 && data.scope !== scope) return null;
  return data;
}
function folderTreeHitKey(target) {
  switch (target.kind) {
    case "folder":
      return `folder:${target.scope}:${target.folderId}`;
    case "reorder":
      return `reorder:${target.scope}:${target.rowKind}:${target.section}:${target.folderId}:${target.targetId}:${target.placement}`;
    case "outside-folder":
      return `outside-folder:${target.scope}`;
  }
}
function evaluateDropTargets(targets, clientX, clientY, item, cachedPrepare) {
  const sorted = [...targets].sort((a, b) => a.order - b.order);
  let preparedByTarget = {};
  let preparedSignature = "";
  const eligible = [];
  const accepts = (entry) => ask(() => entry.accepts(item), `accepts of the drop target ${entry.id}`, false);
  if (cachedPrepare) {
    preparedByTarget = { ...cachedPrepare.preparedByTarget };
    preparedSignature = cachedPrepare.preparedSignature;
    for (const entry of sorted) {
      if (accepts(entry)) eligible.push(entry);
    }
  } else {
    const sigParts = [];
    for (const entry of sorted) {
      if (!accepts(entry)) continue;
      if (entry.prepare) {
        const prep = ask(() => entry.prepare?.(item), `prepare of the drop target ${entry.id}`, void 0);
        if (!prep) continue;
        preparedByTarget[entry.id] = prep.state;
        sigParts.push(`${entry.id}:${prep.signature}`);
      }
      eligible.push(entry);
    }
    preparedSignature = sigParts.join("||");
  }
  let hit = IDLE_DROP_HIT;
  for (const entry of eligible) {
    const res = ask(
      () => entry.hitTest(clientX, clientY, item, preparedByTarget[entry.id]),
      `hitTest of the drop target ${entry.id}`,
      null
    );
    if (res) {
      hit = {
        targetId: entry.id,
        key: res.key,
        data: res.data,
        ghost: res.ghost
      };
      break;
    }
  }
  return {
    hit,
    preparedByTarget,
    preparedSignature
  };
}
const IDLE_DROP_HIT = Object.freeze({
  targetId: "none",
  key: "none",
  data: null
});
const IDLE_DRAG_SNAPSHOT = Object.freeze({
  active: false,
  item: null,
  initialWidth: 220,
  grabOffsetX: 24,
  grabOffsetY: 16,
  startX: 0,
  startY: 0,
  hit: IDLE_DROP_HIT,
  preparedByTarget: Object.freeze({}),
  preparedSignature: ""
});
export {
  DRAG_SERVICE,
  DROP_TARGETS,
  FOLDER_TREE_DRAG_ATTRS,
  IDLE_DRAG_SNAPSHOT,
  IDLE_DROP_HIT,
  asFolderTreeDrop,
  evaluateDropTargets,
  folderTreeHitKey,
  folderTreeTargetId
};
