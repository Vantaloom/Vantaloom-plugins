import * as React from "react";
import type { AgentConversationFlowEvent } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
interface RowLead {
    approval?: NonNullable<AgentConversationFlowEvent["approvalOutcome"]>;
    thought?: {
        count: number;
        durationMs: number;
        streaming: boolean;
        open: boolean;
        toggle: () => void;
    };
    /** 第一个来画前缀的线认领它；同一行里别的线就不再画。卸载时交还。 */
    claim: (claimant: string) => boolean;
    release: (claimant: string) => void;
    /** 认领 / 交还之后让外层重新判断要不要补那条思考线（线可能比外层晚一次提交才画出来）。 */
    settle: () => void;
}
declare const FlowRowLeadContext: React.Context<RowLead | null>;
/** 「思考 3s」「思考 3 次 · 12s」 */
declare function useThoughtLabel(count: number, durationMs: number): string;
/** 线开头的前缀；不在前缀行里、或已被同一行别的线认领时什么都不画。 */
declare function FlowRowLeadPrefix(): React.JSX.Element | null;
/** 行外面那一层：给线上的前缀供数据，并在行下面放思考内容的展开区。 */
declare function RowLeadHost({ event, children }: {
    event: AgentConversationFlowEvent;
    children: React.ReactNode;
}): React.JSX.Element;
/** 没有前缀的行也套一层空的，免得外层行的前缀漏进组里的子行。 */
declare function NoRowLead({ children }: {
    children: React.ReactNode;
}): React.JSX.Element;
declare function hasRowLead(event: AgentConversationFlowEvent): boolean;
export { FlowRowLeadContext, FlowRowLeadPrefix, NoRowLead, RowLeadHost, hasRowLead, useThoughtLabel };
