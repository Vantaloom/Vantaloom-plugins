import { type AgentRuntime } from "../modules/acp/api";
import { type AcpSubagentModelCapability } from "../modules/acp/extension-points";
/** 一份「可用模型与子代理」设置：一个会话的（E6），或工程模板的（L58）。 */
export interface AvailableModelsValue {
    /** 已经有自己的一份（会话：allowedModelsInitialized；工程模板：设了可用模型）。没有 = 显示现在实际看得到的。 */
    owned: boolean;
    allowedModelIds?: readonly string[];
    subagentModelIds?: readonly string[];
    subagentModelSlots?: Readonly<Record<string, string>>;
    subagentInheritDisabled?: boolean;
}
export interface AvailableModelsPatch {
    allowedModelIds?: string[];
    subagentModelIds?: string[];
    subagentModelSlots?: Record<string, string>;
    subagentInheritDisabled?: boolean;
}
export declare function ConversationAvailableModelsDialog({ conversationId, ...rest }: {
    open: boolean;
    onOpenChange: (next: boolean) => void;
    conversationId: string;
    runtimeId: string;
    runtime?: AgentRuntime;
    activePool: "official" | "direct" | "custom";
}): import("react/jsx-runtime").JSX.Element;
/**
 * 双栏「配置可用模型」弹窗本身：左边渠道（网关档）或智能体的虚拟渠道（官方订阅 / 专属直连），右边模型与子代理列。
 * 传入 `machine` 时读取目标机器的 `agentRuntimes.forNode` 与 `modelGateway.forNode`。
 */
export declare function AvailableModelsDialog({ open, onOpenChange, value, onChange, runtimeId, runtime, activePool, machine, subagentCapability, }: {
    open: boolean;
    onOpenChange: (next: boolean) => void;
    value: AvailableModelsValue;
    onChange: (patch: AvailableModelsPatch) => void;
    runtimeId: string;
    runtime?: AgentRuntime;
    activePool: "official" | "direct" | "custom";
    machine?: string;
    subagentCapability?: AcpSubagentModelCapability;
}): import("react/jsx-runtime").JSX.Element;
