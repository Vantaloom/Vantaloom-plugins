import "../../../../../ambient"
/**
 * 头部专属命令（仅全文第 0 位）：内置的 /compact，以及智能体自己报的斜杠命令（ACP available_commands：
 * /plan、/review、/mcp:deploy……——ACP 规定命令只在文首、以「/名字 参数」发出）。命名空间形态（`/model:` `/skill:`
 * `/command:` `/canvas:`）不在这里（#114）：它们落成各自的 token；筛选途中的 `/model ` 是纯文本。
 */
export declare const HEAD_COMMAND_REGEX: RegExp;
/**
 * 切换模型（#114）：`/model:"渠道名:模型名"`，头部专属（全文第 0 位）。显示成
 * `#模型:渠道名:模型名`。一律引号形态（渠道名常带空格）；裸形态只为兜住名字里
 * 本来就带引号的那种。发送拦截（plugins/acp/model-command.ts 的 parseModelCommand）与这里同一条文法。
 */
export declare const MODEL_COMMAND_REGEX: RegExp;
/** 技能命令（文档形态，含前导边界组；扫描器用 ANCHORED 变体）。 */
export declare const SKILL_COMMAND_REGEX: RegExp;
/**
 * 设计画布引用（文档形态）。按**名字**引用而不是 id：用户在菜单里选的是名字，
 * token 也该显示名字——把 `cv_a1b2c3` 摆进消息里既难认、也不像人写的东西。
 * 名称含空白或引号时走引号形态，与 `@"路径"` 成对。
 *
 * **裸形态刻意排除中英文句读**（，。！？；：、,;）：`/canvas:夜航音乐，帮我看看`
 * 必须解成「夜航音乐」，而不是把后半句一起吞进画布名。
 *
 * ⚠️ **这条文法在三处必须逐字同源**：本文件的分段器、composer 侧产出 token 的
 * `canvasTokenLiteral`（prompt-command-providers.ts）、以及后端注入的解析正则
 * （server/prompt_token_canvas.go）。任何一处漂了，用户看到的 chip 与模型收到的
 * 引用就会对不上——而这种错不会报错，只会静默引用错一块画布。
 */
export declare const CANVAS_COMMAND_REGEX: RegExp;
/**
 * 智能体命令（插件斜杠命令 / 工程工作流触发器，#79）：`/command:<名字>`。命名
 * 空间让分段器认得出它而不必知道有哪些命令——以前补全落的是裸 `/名字`，分段器
 * 无从判断，于是 Tab 之后它一直是普通文本。名字文法与发送拦截
 * （agent-conversation-workspace 的 sendChatMessage）同源：字母开头，字母数字
 * `_` `-`。命令只在文首生效。
 */
export declare const COMMAND_TOKEN_REGEX: RegExp;
/** 引号文件路径（文档形态，含前导边界组）。 */
export declare const QUOTED_FILE_REGEX: RegExp;
/** 裸 @ 引用（文档形态，含前导边界组；是否成 chip 再看 isBareAtChipBody）。 */
export declare const BARE_AT_REGEX: RegExp;
/** 拼一个 Git token（引号会被换成「」，免得截断 token）。 */
export declare function gitTokenRaw(repo: string, what?: string): string;
export declare function chatTokenRaw(conversationId: string, title?: string): string;
/** 拼一个文件或文件夹的 `@"路径"` 引用 token（文件夹自动补尾部分隔符，让芯片显示文件夹图标）。 */
export declare function fileTokenRaw(path: string, isFolder?: boolean): string;
export declare const CHAT_REF_PREFIX = "chat:";
export type PromptTokenKind = "slash-head" | "model" | "skill" | "command" | "canvas" | "file" | "chat" | "attach" | "quote" | "git";
/** attach token 的外部解析结果（用户气泡按 label 提供缩略图/名字）。 */
export type PromptTokenAttachmentMeta = {
    /** 图片的 data/http URL（有则悬浮缩略图 + 点击看大图）。 */
    url?: string;
    /** 原始文件名。 */
    name?: string;
    kind?: "image" | "file" | "card" | "workspace";
};
/** quote token 的外部解析结果（点击弹出全文）。 */
export type PromptTokenQuoteMeta = {
    text: string;
    /** 引用来源的一句话描述（如「agent 回复」「工具调用 vantaloom_read」）。 */
    source?: string;
};
export type PromptTokenSegment = {
    type: "token";
    kind: PromptTokenKind;
    /** 含语法的整段原文（如 `@"C:\a b"`、`/skill:review`）。 */
    raw: string;
    /** 显示名基础：slash-head=命令名、skill=技能名、file=basename、chat=会话 id。 */
    name: string;
};
export type PromptSegment = {
    type: "text";
    text: string;
} | PromptTokenSegment;
/** bare `@x` 是否按 chip 处理（含路径分隔符，或是 @chat: 会话引用）。 */
export declare function isBareAtChipBody(body: string): boolean;
/** 路径显示名：basename（尾部分隔符先剥掉，空回退原文）。 */
export declare function pathDisplayName(path: string): string;
/** 路径是否明确指向文件夹（仅尾部分隔符可判定；判不出按文件对待）。 */
export declare function isFolderPath(path: string): boolean;
/** 会话 id 的展示尾段（外部没给标题时的回退显示）。 */
export declare function chatIdTail(id: string): string;
/**
 * 把 wire 字符串解析为 文本/token 混排段。无损往返：
 * `segments.map(s => s.type === "text" ? s.text : s.raw).join("") === text`。
 */
export declare function parsePromptSegments(text: string): PromptSegment[];
/** token 后面是否需要一个空白作分隔（否则紧跟的正文会被吞进 token）。 */
export declare function tokenNeedsTrailingDelimiter(segment: PromptTokenSegment): boolean;
/** token 前面是否必须是空白或文首（`/`、`@` 开头的引用；头部命令只在文首）。 */
export declare function tokenNeedsLeadingBoundary(segment: PromptTokenSegment): boolean;
/** 一段插入文本若恰好是一个 token，它后面要不要补分隔空格（不是 token 照旧补）。 */
export declare function insertNeedsTrailingDelimiter(insert: string): boolean;
/**
 * 把文法要的那一个分隔空格并进相邻的 token（见本节开头）。只并 U+0020 一个，
 * 用户多打的空格、换行原样留在正文里。无损：拼接仍逐字节等于原文。
 */
export declare function absorbTokenDelimiters(segments: PromptSegment[]): PromptSegment[];
/**
 * 显示在 token 名前面的符号：内置命令 `/`；引用（文件 / 会话 / 画布）`@`；
 * 技能 / 智能体命令 / 附件 / 引文 `#`。
 */
export declare function tokenSegmentMark(segment: PromptTokenSegment): string;
/**
 * 命名空间 token 名字前的类别（#79）：`@画布:名称`、`#技能:名称`、`#命令:名称`。
 * 其余 token 不带类别（文件、会话、附件本身就认得出来）。
 */
export declare function tokenSegmentNamespaceLabel(kind: PromptTokenKind): string;
/** 色调：内置命令 / 技能 / 智能体命令绿色，引用 / 附件蓝色。 */
export declare function tokenSegmentTone(segment: PromptTokenSegment): "command" | "reference";
