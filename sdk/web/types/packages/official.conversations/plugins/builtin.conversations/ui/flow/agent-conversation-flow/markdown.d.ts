import type { AgentDeliverableContext } from "./types";
import { DeliverableImage } from "./markdown/deliverable-media";
import { loadKatex } from "./markdown/math-katex";
import { MermaidDiagram } from "./markdown/mermaid-diagram";
declare function AgentMarkdown({ content, isStreaming, deliverable, }: {
    content: string;
    isStreaming?: boolean;
    deliverable?: AgentDeliverableContext;
}): import("react/jsx-runtime").JSX.Element;
export { AgentMarkdown, DeliverableImage, loadKatex, MermaidDiagram };
