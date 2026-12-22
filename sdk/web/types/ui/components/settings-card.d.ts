import * as React from "react";
declare function SettingsCard({ title, action, className, children, }: {
    title?: React.ReactNode;
    action?: React.ReactNode;
    className?: string;
    children: React.ReactNode;
}): React.JSX.Element;
declare function SettingsRow({ children, className }: {
    children: React.ReactNode;
    className?: string;
}): React.JSX.Element;
/** 行左边的标签：一行正文字号，放不下截断。 */
declare function SettingsRowLabel({ children, className }: {
    children: React.ReactNode;
    className?: string;
}): React.JSX.Element;
export { SettingsCard, SettingsRow, SettingsRowLabel };
