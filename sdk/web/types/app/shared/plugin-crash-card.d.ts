import * as React from "react";
export interface PluginCrashCardProps {
    title: string;
    detail: string;
    retryLabel: string;
    manageLabel?: string;
    onRetry: () => void;
    onManage?: () => void;
    compact?: boolean;
    className?: string;
}
export declare function PluginCrashCard({ title, detail, retryLabel, manageLabel, onRetry, onManage, compact, className, }: PluginCrashCardProps): React.JSX.Element;
