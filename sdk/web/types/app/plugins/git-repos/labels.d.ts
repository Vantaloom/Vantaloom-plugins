import type { GitFileStatus, GitOperation } from "./api";
export declare const GIT_STATUS_LETTER: Record<GitFileStatus, {
    letter: string;
    label: string;
}>;
export declare const GIT_OPERATION_LABEL: Record<GitOperation["kind"], string>;
