import type { AgentConversationFlowEvent, AgentConversationFlowFile, ToolResultRow } from "../types";
declare function ToolResultView({ event, onOpenFile, }: {
    event: AgentConversationFlowEvent;
    onOpenFile?: (file: AgentConversationFlowFile) => void;
}): import("react/jsx-runtime").JSX.Element | null;
declare function ShellToolResultView({ event, onOpenFile, }: {
    event: AgentConversationFlowEvent;
    onOpenFile?: (file: AgentConversationFlowFile) => void;
}): import("react/jsx-runtime").JSX.Element;
declare function ToolResultRowView({ row, onOpenFile, }: {
    row: ToolResultRow;
    onOpenFile?: (file: AgentConversationFlowFile) => void;
}): import("react/jsx-runtime").JSX.Element;
declare function ShellElapsedBadge({ startedAtMs }: {
    startedAtMs: number;
}): import("react/jsx-runtime").JSX.Element;
export { ToolResultView, ShellToolResultView, ToolResultRowView, ShellElapsedBadge, };
