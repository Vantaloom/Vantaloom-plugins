import "../../../../../ambient"
import * as React from "react";
type RowOpenListener = () => void;
type FlowRowOpenStore = {
    /** 读一行的展开态；用户没有选过时回退到调用方给的默认值。 */
    read(rowId: string, defaultOpen: boolean): boolean;
    /** 写入用户选择：唤醒这一行 + 通知容器抓锚。 */
    write(rowId: string, next: boolean): void;
    subscribe(rowId: string, listener: RowOpenListener): () => void;
    /**
     * 换分桶（换会话）。**必须在子行渲染之前调用**——布局副作用是子先父后，
     * 等到父的副作用才换桶，行已经按默认值量过一次高度了（回来的那一帧会闪）。
     * 因此它只做静默替换，广播留给 flushRebind 在副作用里补。同键重复调用无效。
     */
    rebind(memoryKey: string | undefined, saved?: ReadonlyMap<string, boolean>): void;
    /** 把 rebind 欠下的那次广播补掉（在布局副作用里调用）。 */
    flushRebind(): void;
    /** 展开/收起发生时的回调（容器用它抓展开锚）。传 undefined 解绑。 */
    setToggleHandler(handler: ((rowId: string, next: boolean) => void) | undefined): void;
};
declare function createFlowRowOpenStore(): FlowRowOpenStore;
declare const FlowRowOpenContext: React.Context<FlowRowOpenStore>;
/**
 * 一行的展开态。
 *
 * `rowId` 必须**稳定且唯一**：一律从事件 id 派生，一行有多个互不相干的开关时
 * 加显式后缀（`${event.id}:raw`、`${event.id}:files`）。
 *
 * `defaultOpen` 是**用户没有选过时**的取值，每次渲染都重新读——所以像
 * 「跟着 autoOpen 走」「流式期间自动展开」这类由 props 推导的默认值不需要再写
 * 同步 effect：默认值一变，没被用户碰过的行自然跟着变；被用户碰过的行则守住
 * 自己的选择（这正是旧的 `useEffect(() => setOpen(autoOpen))` 做不到的一半）。
 */
declare function useRowOpen(rowId: string, defaultOpen?: boolean): [boolean, (next: boolean) => void];
export { FlowRowOpenContext, createFlowRowOpenStore, useRowOpen, type FlowRowOpenStore, };
