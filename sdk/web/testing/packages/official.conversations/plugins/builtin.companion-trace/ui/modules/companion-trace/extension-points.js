const TRACE_PANEL_SEAM = "companion.panel.trace";
const TRACE_KINDS = "companion.trace.kinds";
const TRACE_KIND_ANY = "*";
const TRACE_SLOTS = {
  /** 搜索框右边的按钮（筛选、跟随最新之后）。context: TraceToolbarContext。 */
  toolbar: "companion.trace.toolbar",
  /** 工具详情最下面（详情之后、同一块滚动里），比如这条调用的审批记录（L75）。context: TraceDetailProps。 */
  detailFooter: "companion.trace.detailFooter"
};
function pickTraceKind(entries, event) {
  const sorted = [...entries].sort((a, b) => (a.order ?? 100) - (b.order ?? 100));
  const hit = (entry) => !entry.match || entry.match(event);
  return sorted.find((entry) => entry.kinds.includes(event.kind) && hit(entry)) ?? sorted.find((entry) => entry.kinds.includes(TRACE_KIND_ANY) && hit(entry));
}
const TRACE_EVENTS = {
  /** 打开右侧「轨迹」卡片，选中这个会话里的这一条事件（对话流里计划调用那一行点了就发这个）。 */
  reveal: "companion-trace/reveal"
};
export {
  TRACE_EVENTS,
  TRACE_KINDS,
  TRACE_KIND_ANY,
  TRACE_PANEL_SEAM,
  TRACE_SLOTS,
  pickTraceKind
};
