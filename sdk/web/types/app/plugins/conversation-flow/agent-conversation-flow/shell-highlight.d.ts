import * as React from "react";
type ShellTokenKind = "command" | "operator" | "flag" | "string" | "variable" | "number" | "arg" | "comment";
interface ShellToken {
    text: string;
    kind?: ShellTokenKind;
}
export declare function tokenizeShell(src: string): ShellToken[];
export declare function ShellCommandText({ command }: {
    command: string;
}): React.JSX.Element;
export {};
