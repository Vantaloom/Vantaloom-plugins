import { type ClashNodeSummary, type ProxyItem, type SelectableProxyOption, type UnparsedSubscriptionProxy } from "@vantaloom/contracts";
/** L63 之前钉到订阅成员的绑定写成 `<订阅 id>::<成员名>`，现在等于绑定这个订阅（后端解析时同样处理）。 */
export declare function normalizeProxyBinding(value: string): string;
export declare function isSubscriptionItem(item: ProxyItem): boolean;
export type SubscriptionMemberState = {
    kind: "selected";
    member: ClashNodeSummary;
} | {
    kind: "unselected";
} | {
    kind: "missing";
    name: string;
};
/** 订阅当前等于哪个成员：选中且还在 / 还没选 / 选中的那个更新后不在了（要用户重选）。 */
export declare function subscriptionMemberState(item: ProxyItem): SubscriptionMemberState;
/** 成员测速的延迟文字；没测过 / 不通返回 null（不通由调用方另外标）。 */
export declare function memberLatencyText(member: ClashNodeSummary): string | null;
/** 成员下拉的搜索：名字或协议包含关键词（不分大小写），保持原顺序。 */
export declare function filterMembers(members: readonly ClashNodeSummary[], query: string): readonly ClashNodeSummary[];
/** 成员超过这个数，下拉顶上放搜索框（ui-standards §11）。 */
export declare const MEMBER_SEARCH_THRESHOLD = 8;
/** 解析失败明细的一行：名字或行号 + 原因。 */
export declare function unparsedLine(u: UnparsedSubscriptionProxy): string;
export interface ProxyOptionLabels {
    direct: string;
    followDefault: string;
    followDefaultWith: (label: string) => string;
    /** 订阅还没选成员。 */
    unselected: (subscription: string) => string;
    /** 订阅选中的成员更新后不在了。 */
    missing: (subscription: string, member: string) => string;
}
export interface ProxySelectOption {
    value: string;
    label: string;
}
/** 一个代理条目在下拉框 / 参数页里的名字：订阅写成「订阅名 · 当前成员」，没选 / 已消失也照实写。 */
export declare function proxyEntryLabel(option: SelectableProxyOption | undefined, item: ProxyItem | undefined, labels: ProxyOptionLabels): string | undefined;
/**
 * 代理下拉框的选项：跟随默认（可选）、直连、每个启用的条目一项——订阅只出一项，不列出它的成员。
 * value 是已归一化的当前值；不在列表里的（停用 / 已删的条目）补一项，避免下拉框显示空白。
 */
export declare function buildProxySelectOptions(params: {
    options: readonly SelectableProxyOption[];
    items: readonly ProxyItem[];
    value: string;
    includeFollowDefault: boolean;
    defaultProxyId: string;
    labels: ProxyOptionLabels;
}): ProxySelectOption[];
