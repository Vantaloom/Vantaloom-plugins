import * as React from "react";
import type { AgentDeliverableContext } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
import { DeliverableImage } from "./markdown/deliverable-media";
import { loadKatex } from "./markdown/math-katex";
import { MermaidDiagram } from "./markdown/mermaid-diagram";
declare function AgentMarkdown({ content, isStreaming, deliverable, }: {
    content: string;
    isStreaming?: boolean;
    deliverable?: AgentDeliverableContext;
}): React.JSX.Element;
export { AgentMarkdown, DeliverableImage, loadKatex, MermaidDiagram };
