import * as React from "react";
export declare function ConversationSettingsCard({ title, action, children, }: {
    title: string;
    action?: React.ReactNode;
    children: React.ReactNode;
}): import("react/jsx-runtime").JSX.Element;
export declare function ConversationSettingsRow({ children, className, }: {
    children: React.ReactNode;
    className?: string;
}): import("react/jsx-runtime").JSX.Element;
export declare function formatConversationSettingsTime(unixMs: number | undefined): string;
