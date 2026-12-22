export declare const PEER_SURFACE_ATTR = "data-vtl-peer-surface";
export declare function isInsidePeerSurface(target: EventTarget | null): boolean;
type DismissEvent = {
    target: EventTarget | null;
    defaultPrevented: boolean;
    preventDefault: () => void;
};
/**
 * 包一层 onInteractOutside：先跑调用方自己的处理，再把发生在并列表面里的
 * 交互拦下（preventDefault = 不关闭）。
 */
export declare function keepOpenOnPeerSurface<E extends DismissEvent>(handler?: (event: E) => void): (event: E) => void;
export {};
