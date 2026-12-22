import * as React from "react";
import type { AgentConversationFlowAttachment, AgentConversationFlowEvent, AgentConversationFlowRowActions, AgentDeliverableContext } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
/** 宿主给的「这一行该多出哪些项」；不给 = 行的右键菜单只有自己那几项。 */
declare const FlowRowActionsContext: React.Context<AgentConversationFlowRowActions | null>;
/** 接在一行自己的右键菜单后面：宿主登记的附加项（同组挨着，组之间、与前面的项之间各一道分隔线）。 */
declare function FlowRowActionItems({ event }: {
    event: AgentConversationFlowEvent;
}): React.JSX.Element | null;
/**
 * 图片附件的可取地址：老事件带 data URL；#67 起只带保管库地址，经宿主的
 * resolveImageSrc 解析成会话作用域的读取 URL。都没有时返回 undefined。
 */
declare function attachmentImageSrc(attachment: Pick<AgentConversationFlowAttachment, "url" | "ref">, deliverable?: AgentDeliverableContext): string | undefined;
declare function UserAttachmentChip({ attachment, deliverable, }: {
    attachment: AgentConversationFlowAttachment;
    deliverable?: AgentDeliverableContext;
}): React.JSX.Element;
export { attachmentImageSrc, FlowRowActionItems, FlowRowActionsContext, UserAttachmentChip, };
