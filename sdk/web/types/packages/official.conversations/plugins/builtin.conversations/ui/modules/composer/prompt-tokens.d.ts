import "../../../../../ambient"
import * as React from "react";
import { absorbTokenDelimiters, BARE_AT_REGEX, CANVAS_COMMAND_REGEX, chatIdTail, chatTokenRaw, COMMAND_TOKEN_REGEX, fileTokenRaw, HEAD_COMMAND_REGEX, insertNeedsTrailingDelimiter, isBareAtChipBody, isFolderPath, parsePromptSegments, pathDisplayName, QUOTED_FILE_REGEX, SKILL_COMMAND_REGEX, tokenNeedsLeadingBoundary, tokenNeedsTrailingDelimiter, tokenSegmentMark, tokenSegmentNamespaceLabel, tokenSegmentTone, type PromptSegment, type PromptTokenAttachmentMeta, type PromptTokenKind, type PromptTokenQuoteMeta, type PromptTokenSegment } from "./prompt-token-parse";
declare const PROMPT_TOKEN_CLASS = "vtl-prompt-token";
declare const PROMPT_TOKEN_MARK_CLASS = "vtl-prompt-token-mark";
declare const PROMPT_TOKEN_ICON_CLASS = "vtl-prompt-token-icon";
declare const PROMPT_TOKEN_NAME_CLASS = "vtl-prompt-token-name";
/**
 * token 的最终显示名（chat 段可用外部标题解析器覆盖 id 尾段）。命名空间 token
 * 带类别：`画布:名称`、`技能:名称`、`命令:名称`（#79）、`模型:渠道:模型`（#114）。
 */
declare function tokenSegmentDisplayName(segment: PromptTokenSegment, resolveChatTitle?: (id: string) => string | undefined): string;
/** attach token 是否图片标记（`pic_*`；否则是 `file_*`）。 */
declare function attachTokenIsImage(label: string): boolean;
declare function TokenPreviewPopover({ anchor, open, onOpenChange, children, }: {
    anchor: HTMLElement | null;
    open: boolean;
    onOpenChange: (open: boolean) => void;
    children: React.ReactNode;
}): import("react/jsx-runtime").JSX.Element | null;
/** 图片预览内容（比原来的悬停缩略图稍大）。 */
declare function TokenImagePreview({ url, name }: {
    url: string;
    name?: string;
}): import("react/jsx-runtime").JSX.Element;
/** 引用全文预览内容。 */
declare function TokenQuotePreview({ meta }: {
    meta: PromptTokenQuoteMeta;
}): import("react/jsx-runtime").JSX.Element;
/**
 * 把整段 wire 文本渲染为 文本 + token 的 inline 混排序列。
 * 换行的保留（whitespace-pre-wrap）由调用方容器负责，本组件只输出 inline 内容。
 * 文法要的分隔空格并进 token（显示成外边距，见 absorbTokenDelimiters）。
 */
declare function PromptTokenChips({ text, resolveChatTitle, resolveAttachmentToken, resolveQuoteToken, }: {
    text: string;
    resolveChatTitle?: (id: string) => string | undefined;
    /** 按 label（pic_1/file_2）解析附件元数据；给了才能点开预览。 */
    resolveAttachmentToken?: (label: string) => PromptTokenAttachmentMeta | undefined;
    /** 按 label（quote_1）解析引用内容；给了才可点开全文。 */
    resolveQuoteToken?: (label: string) => PromptTokenQuoteMeta | undefined;
}): import("react/jsx-runtime").JSX.Element;
export { parsePromptSegments, absorbTokenDelimiters, insertNeedsTrailingDelimiter, tokenNeedsLeadingBoundary, tokenNeedsTrailingDelimiter, PromptTokenChips, TokenPreviewPopover, TokenImagePreview, TokenQuotePreview, HEAD_COMMAND_REGEX, SKILL_COMMAND_REGEX, CANVAS_COMMAND_REGEX, COMMAND_TOKEN_REGEX, QUOTED_FILE_REGEX, BARE_AT_REGEX, isBareAtChipBody, pathDisplayName, isFolderPath, chatIdTail, chatTokenRaw, fileTokenRaw, attachTokenIsImage, PROMPT_TOKEN_CLASS, PROMPT_TOKEN_MARK_CLASS, PROMPT_TOKEN_ICON_CLASS, PROMPT_TOKEN_NAME_CLASS, tokenSegmentDisplayName, tokenSegmentMark, tokenSegmentNamespaceLabel, tokenSegmentTone, type PromptSegment, type PromptTokenKind, type PromptTokenSegment, type PromptTokenAttachmentMeta, type PromptTokenQuoteMeta, };
