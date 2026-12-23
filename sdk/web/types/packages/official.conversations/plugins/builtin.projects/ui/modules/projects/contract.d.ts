import "../../../../../ambient"
export interface ProjectMachineRootMeta {
    label?: string;
    readOnly?: boolean;
}
/** 工程的基础设置：只在工程里「+」新建会话时套到新会话上，之后改不影响已有会话。 */
export interface ProjectTemplate {
    /** 可用文件夹（新会话的工作文件夹，远端机器文件夹以 `machine://<nodeId>/<path>` 表示）。 */
    workspaceRoots: readonly string[];
    /** 设了可用模型（false = 不管，新会话照智能体 / 渠道原来的规则）。 */
    modelsSet: boolean;
    /** 网关模型（`渠道::模型`）；只套给网关档的新会话。 */
    allowedModelIds: readonly string[];
    subagentModelIds: readonly string[];
    subagentInheritDisabled: boolean;
    /** 所在机器（新会话建在哪台机器上；空 = 本机）。 */
    machineId: string;
    /** 可访问机器（多机互联之前只存）。 */
    accessibleMachineIds: readonly string[];
    /** 远端 `machine://` 文件夹附加元数据（`label` / `readOnly`），无附加元数据时省略以保持结构最小。 */
    machineWorkspaceMeta?: Readonly<Record<string, ProjectMachineRootMeta>>;
}
export declare const EMPTY_TEMPLATE: ProjectTemplate;
export interface ProjectRecord {
    id: string;
    title: string;
    template: ProjectTemplate;
    /** 工程里的顶层会话 id（按加入先后）。 */
    conversationIds: readonly string[];
    pinned: boolean;
    createdAt: number;
    updatedAt: number;
    revision: number;
    /** L96：工程存储与中央仓库所在的宿主机器 nodeId（本机为空）。 */
    ownerNodeId?: string;
}
/** 删工程时它的会话：保留为普通会话 / 保留为临时会话 / 一起删。 */
export type ProjectSessionsChoice = "keep" | "keep-temporary" | "delete";
export interface ProjectPatch {
    title?: string;
    template?: ProjectTemplate;
    pinned?: boolean;
}
/** Encodes `(nodeId, nativePath)` into canonical `machine://<nodeId>/<path>` matching Go `node.FormatWorkspaceURI`. */
export declare function formatMachineWorkspaceUri(nodeId: string, nativePath: string): string;
/** Parses plain local paths or `machine://<nodeId>/<path>` URIs matching Go `node.ParseWorkspaceURI`. */
export declare function parseMachineWorkspaceUri(raw: string): {
    isRemote: boolean;
    nodeId: string;
    path: string;
} | null;
