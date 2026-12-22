import * as React from "react";
export type FlipListOptions = {
    /** 参与动画的项（容器内的后代）。 */
    itemSelector: string;
    /** 项的稳定键（通常读一个 data 属性）。 */
    keyOf: (element: HTMLElement) => string | null | undefined;
    /** 为假时这次只刷新基准、不动画。 */
    enabled?: () => boolean;
};
export declare function useFlipList(containerRef: React.RefObject<HTMLElement | null>, options: FlipListOptions): {
    capture: () => void;
};
