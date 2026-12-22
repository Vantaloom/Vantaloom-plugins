export type FlipMeasure = {
    /** 布局位置（不含位移；相对滚动容器的内容坐标）。 */
    layoutTop: number;
    /** 此刻元素身上的位移（上一段动画还没走完时非 0）。 */
    currentOffset: number;
};
/**
 * 每个要动的项从哪儿开始（位移 px）。没有上一次记录的项（新出现的）不动——它有
 * 自己的进场动画；位移不到 minDelta 的也不动。
 */
export declare function planFlip(previousLayout: ReadonlyMap<string, number>, next: ReadonlyMap<string, FlipMeasure>, captured?: ReadonlyMap<string, number> | null, minDelta?: number): Map<string, number>;
/** 解析计算样式里的 `translate`（"none" | "x" | "x y" | "x y z"）的纵向分量。 */
export declare function translateY(value: string | null | undefined): number;
