import type { AgentConversationFlowEvent, AgentConversationFlowFile } from "./types";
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
}): import("react/jsx-runtime").JSX.Element;
