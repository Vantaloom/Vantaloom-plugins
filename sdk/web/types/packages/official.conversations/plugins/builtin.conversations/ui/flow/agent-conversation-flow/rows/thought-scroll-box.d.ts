import * as React from "react";
/**
 * 思考正文的固定高度滚动框（#261）：最多 6 行高，超出在框里滚（滚动条隐藏）。
 * 流式时贴底跟随最新内容；用户在框里往上翻了就不再拽回去，翻回底部再恢复跟随。
 */
declare function ThoughtScrollBox({ isStreaming, contentKey, className, children, }: {
    isStreaming: boolean;
    contentKey: string;
    /** 来信正文也用这个框（rows/mail-line.tsx），只换样式类。 */
    className?: string;
    children: React.ReactNode;
}): import("react/jsx-runtime").JSX.Element;
export { ThoughtScrollBox };
