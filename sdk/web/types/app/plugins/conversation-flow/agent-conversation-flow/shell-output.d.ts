import * as React from "react";
import { type ShellOutputReader } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/shell-output-window";
export declare const ShellOutputContext: React.Context<{
    reader?: ShellOutputReader;
    memoryKey?: string;
}>;
export declare const ToolResultVisibilityContext: React.Context<boolean>;
type ShellOutputViewProps = {
    commandId?: string;
    reader?: ShellOutputReader;
    memoryKey?: string;
    fallbackOutput?: string;
    running: boolean;
    failed?: boolean;
    diagnostic?: string;
    enabled?: boolean;
    fill?: boolean;
};
/** Shared by inline commands and picture-in-picture; folded rows do no log I/O. */
export declare function ShellOutputView(props: ShellOutputViewProps): React.JSX.Element;
export {};
