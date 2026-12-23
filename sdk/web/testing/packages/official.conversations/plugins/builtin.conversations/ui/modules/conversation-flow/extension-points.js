const FLOW_ROWS = "conversation.flow-rows";
const FLOW_EVENT_FILTERS = "conversation.flow-event-filters";
const FLOW_ROW_ANY = "*";
function pickFlowRow(entries, event) {
  for (const entry of entries) {
    if (entry.kinds.includes(event.kind) && (!entry.match || entry.match(event))) return entry;
  }
  for (const entry of entries) {
    if (entry.kinds.includes(FLOW_ROW_ANY) && (!entry.match || entry.match(event))) return entry;
  }
  return void 0;
}
const FLOW_ROUND_LAYOUTS = "conversation.flow-round-layouts";
const FLOW_ROW_ACTIONS = "conversation.flow-row-actions";
const FLOW_SLOTS = {
  /** 组头那一行后面的小件（计划的「◯ 步骤 x/y」）。context: RoundHeadContext */
  roundHeadInline: "conversation-flow.round-head.inline",
  /** 组头下面、组内容上面的一块（计划的任务卡）；组收起时也在。context: RoundHeadContext */
  roundHeadBelow: "conversation-flow.round-head.below"
};
export {
  FLOW_EVENT_FILTERS,
  FLOW_ROUND_LAYOUTS,
  FLOW_ROWS,
  FLOW_ROW_ACTIONS,
  FLOW_ROW_ANY,
  FLOW_SLOTS,
  pickFlowRow
};
