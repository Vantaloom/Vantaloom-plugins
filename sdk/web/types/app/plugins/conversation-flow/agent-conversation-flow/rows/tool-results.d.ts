import * as React from "react";
import type { AgentConversationFlowEvent, AgentConversationFlowFile, ToolResultRow } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
declare function ToolResultView({ event, onOpenFile, }: {
    event: AgentConversationFlowEvent;
    onOpenFile?: (file: AgentConversationFlowFile) => void;
}): React.JSX.Element | null;
declare function ShellToolResultView({ event, onOpenFile, }: {
    event: AgentConversationFlowEvent;
    onOpenFile?: (file: AgentConversationFlowFile) => void;
}): React.JSX.Element;
declare function ToolResultRowView({ row, onOpenFile, }: {
    row: ToolResultRow;
    onOpenFile?: (file: AgentConversationFlowFile) => void;
}): React.JSX.Element;
declare function ShellElapsedBadge({ startedAtMs }: {
    startedAtMs: number;
}): React.JSX.Element;
export { ToolResultView, ShellToolResultView, ToolResultRowView, ShellElapsedBadge, };
