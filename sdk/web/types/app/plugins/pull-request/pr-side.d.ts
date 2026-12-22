import * as React from "react";
import { type PrBug, type PullRequest } from "@vantaloom/plugin-sdk/plugins/pull-requests/api";
export declare function PrSidePanel({ pr, onJumpBug, onOpenConversation, conversationTitle, }: {
    pr: PullRequest;
    onJumpBug: (bug: PrBug) => void;
    /** 审查是从哪个会话发起的：点了回到那个会话。 */
    onOpenConversation: (conversationId: string) => void;
    conversationTitle: (conversationId: string) => string;
}): React.JSX.Element;
