import * as React from "react";
import type { AgentConversationFlowEvent, AgentConversationFlowFile } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
export declare const COLLAPSED_CHANGE_FILES_THRESHOLD = 10;
export declare function openFlowFile(event: AgentConversationFlowEvent, file: AgentConversationFlowFile, onOpenFile?: (file: AgentConversationFlowFile) => void): void;
export declare function changeTotals(event: AgentConversationFlowEvent, files: AgentConversationFlowFile[]): {
    additions?: number;
    deletions?: number;
};
export declare function ChangeFilesDialog({ open, onOpenChange, event, files, onOpenFile, }: {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    event: AgentConversationFlowEvent;
    files: AgentConversationFlowFile[];
    onOpenFile?: (file: AgentConversationFlowFile) => void;
}): React.JSX.Element;
