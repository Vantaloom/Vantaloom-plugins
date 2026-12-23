/**
 * 单个用户自建具名智能体的独立参数编辑面板（仅在展开某个自定义智能体时渲染；与底层适配器全局环境完全隔离）。
 */
export declare function AcpCustomAgentEditor({ runtimeId, }: {
    runtimeId: string;
}): import("react/jsx-runtime").JSX.Element;
/**
 * 每个 ACP 适配器插件（Vantaloom / Claude Code / Codex / Antigravity）的设置页：
 *   1. 上方「自定义智能体」：新建并命名智能体、独立固化各智能体的连接方式/别名/代理/模型；
 *   2. 下方「全局运行环境」：仅保留底层 Agent 位置检测与下载部署，彻底剥离智能体实例参数。
 */
export declare function AcpAdapterSettingsPage({ runtimeId, defaultDisplayName, }: {
    runtimeId: string;
    defaultDisplayName: string;
}): import("react/jsx-runtime").JSX.Element;
