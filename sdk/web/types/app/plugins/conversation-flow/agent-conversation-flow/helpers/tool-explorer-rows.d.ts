import { type AgentConversationFlowEvent, type AgentConversationFlowFile, type ToolResultRow } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
export declare function buildToolResultRows(event: AgentConversationFlowEvent): ToolResultRow[];
export declare function toolRowFromFile(event: AgentConversationFlowEvent, file: AgentConversationFlowFile, index: number): ToolResultRow;
export declare function buildExplorerToolRows(rootRows: ToolResultRow[], detail: string): ToolResultRow[];
export declare function parseExplorerDetail(detail: string): {
    sections: Array<{
        root: ToolResultRow;
        children: ToolResultRow[];
    }>;
    orphans: ToolResultRow[];
    hints: ToolResultRow[];
};
export declare function attachExplorerPaths(rows: ToolResultRow[], rootPath?: string, machineId?: string): ToolResultRow[];
export declare function plainToolDetailRows(detail: string): ToolResultRow[];
export declare function normalizeToolLabel(label: string): string;
export declare function joinToolPath(rootPath: string, parts: string[]): string;
export declare function decorateToolTreeRows(rows: ToolResultRow[]): ToolResultRow[];
export declare function hasFollowingLevel(rows: ToolResultRow[], currentIndex: number, level: number): boolean;
