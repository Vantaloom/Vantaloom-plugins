import type { Context } from "@vantaloom/workbench-kernel";
import type { ConversationRecord } from "@vantaloom/plugin-sdk/plugins/conversation-data/api";
export type OpenableConversation = Pick<ConversationRecord, "id" | "title" | "unread" | "forkStatus">;
/** 打开了给 true；Fork 还在复制、打不开给 false。 */
export declare function openConversation(ctx: Context, c: OpenableConversation): boolean;
