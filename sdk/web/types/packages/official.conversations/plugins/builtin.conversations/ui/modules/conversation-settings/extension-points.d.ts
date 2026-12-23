import "../../../../../ambient"
import "cordis"
import type * as React from "react";
import type { LabelText } from "@vantaloom/workbench-kernel";
export declare const CONVERSATION_SETTINGS_PAGES = "conversation-settings.pages";
export declare const CONVERSATION_SETTINGS_EVENTS: {
    readonly open: "conversation-settings/open";
    readonly close: "conversation-settings/close";
};
declare module "cordis" {
    interface Events {
        "conversation-settings/open"(conversationId: string, section?: string): void;
        "conversation-settings/close"(): void;
    }
}
export interface ConversationSettingsPageEntry {
    /** 同 id 后登记的取代先登记的；也是打开弹窗时 section 用的 id。 */
    id: string;
    order?: number;
    label: LabelText;
    icon: React.ComponentType<{
        className?: string;
    }>;
    description?: LabelText;
    /** main = 和「会话概览」同一组（细线上面）；不写 = 细线下面那一组。 */
    group?: "main";
    render: (context: {
        conversationId: string;
    }) => React.ReactNode;
}
