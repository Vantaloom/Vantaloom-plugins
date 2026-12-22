import type { Context } from "cordis"
import { FLOW_ROUND_LAYOUTS, type FlowRoundLayoutEntry } from "@vantaloom/plugin-sdk/plugins/conversation-flow/extension-points"

/** 每一轮的几块按 状态、过程、回复、产物 排好交过来；把状态挪到最后。 */
export function apply(ctx: Context) {
  ctx.ui.contribute<FlowRoundLayoutEntry>(FLOW_ROUND_LAYOUTS, {
    id: "example.status-last",
    arrange: (blocks) => [...blocks.filter((block) => block.part !== "status"), ...blocks.filter((block) => block.part === "status")],
  })
}
