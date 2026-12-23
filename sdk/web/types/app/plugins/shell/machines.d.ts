import "cordis"
import { type Context, Service } from "@vantaloom/workbench-kernel";
import type { Machine } from "./extension-points";
export declare const MACHINES_SERVICE = "machines";
export declare class MachinesService extends Service {
    static provide: string;
    private readonly machines;
    constructor(ctx: Context);
    subscribe: (listener: () => void) => (() => void);
    /** 全部机器，本机排第一；没变时给回同一个数组。 */
    list: () => readonly Machine[];
    /** 按 id 或它的另一个写法找。 */
    find: (id: string) => Machine | undefined;
    /** 在线的其他机器的节点 id，可以直接给 ctx.backend.forNode。 */
    onlineRemoteNodeIds: () => string[];
    /** 这台机器真的不在了；来源正在换版本、还没取到列表时答否，按离线处理。 */
    gone: (id: string) => boolean;
    /** 去哪一页连接别的机器（「定制与扩展」弹窗里的页 id）；没有来源时没有。 */
    connectPage: () => string | undefined;
}
declare module "cordis" {
    interface Context {
        machines: MachinesService;
    }
}
export declare function useMachines(): readonly Machine[];
/** 去哪一页连接别的机器；没有来源时 undefined。 */
export declare function useMachineConnectPage(): string | undefined;
