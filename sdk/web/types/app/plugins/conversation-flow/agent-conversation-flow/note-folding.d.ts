import type { AgentConversationFlowEvent } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
/**
 * 后台唤醒锚：后台子代理完成通知自动唤醒的新 run，其起点是 noteKind="bg-wake"
 * 的系统提醒行（存量对话没有 noteKind，按后端固定标题识别）。
 *
 * 它是**轮次切点**。普通 system-note（压缩续跑/收件送达/运行中通知）不切轮
 * ——只有这个锚例外：唤醒 run 没有用户消息，不切轮时它会并进上一个视觉轮，
 * 于是唤醒 run 的简短补话成了该轮「最后的最终回复」，把上一个 run 真正的详细
 * 汇报吸进「已处理」折叠组（0.15.x 用户实测的分组缺陷）。
 */
export declare function isBackgroundWakeNote(event: AgentConversationFlowEvent): boolean;
