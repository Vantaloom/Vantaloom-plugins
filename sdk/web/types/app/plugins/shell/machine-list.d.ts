import { type Context } from "@vantaloom/workbench-kernel";
import { type Machine } from "./extension-points";
export declare function machineNameOf(machines: readonly Machine[], id: string): string;
export declare class MachineList {
    private source;
    private unsubSource;
    /** 来源刚撤下，等着看是不是在换版本。 */
    private replacing;
    private readonly listeners;
    private readonly ctx;
    constructor(ctx: Context);
    private sourceIsOff;
    private emit;
    subscribe: (listener: () => void) => (() => void);
    private read;
    /** 全部机器，本机排第一；没变时给回同一个数组。 */
    list: () => readonly Machine[];
    find: (id: string) => Machine | undefined;
    /** 在线的其他机器的节点 id，可以直接给 ctx.backend.forNode。 */
    onlineRemoteNodeIds: () => string[];
    /** 这台机器真的不在了：列表里没有它，或者来源停用了。来源正在换版本、还没取到列表时答否，按离线处理，别丢它的东西。 */
    gone: (id: string) => boolean;
    /** 去哪一页连接别的机器（「定制与扩展」弹窗里的页 id）；没有来源时没有。 */
    connectPage: () => string | undefined;
}
