export type ShellOutputPage = {
    output: string;
    startOffset?: number;
    endOffset?: number;
    totalBytes?: number;
    hasEarlier?: boolean;
    hasMore?: boolean;
    truncated?: boolean;
    source?: string;
    reset?: boolean;
    outputError?: string;
    /** Why the command itself failed (task error), as opposed to outputError. */
    diagnostic?: string;
};
export type ShellOutputReadOptions = {
    before?: number;
    after?: number;
    limit?: number;
    signal?: AbortSignal;
};
export type ShellOutputReader = (commandId: string, options: ShellOutputReadOptions) => Promise<ShellOutputPage>;
export type ShellOutputBuffer = {
    pages: ShellOutputPage[];
    output: string;
    start: number;
    end: number;
    total: number;
    hasEarlier: boolean;
    hasMore: boolean;
    pageable: boolean;
    diagnostic?: string;
};
/** Merge only contiguous byte ranges; trim complete pages so UTF-8 cursors stay valid. */
export declare function mergeShellOutputPage(previous: ShellOutputBuffer | null, page: ShellOutputPage, direction: "latest" | "append" | "prepend"): ShellOutputBuffer;
