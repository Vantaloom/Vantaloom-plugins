/** 一次滚动采样：scrollTop 与采样时刻（ms）。 */
export type ScrollSample = {
    top: number;
    at: number;
};
/**
 * 往上滚的速度（px/ms，往上为正，往下或停着为 0）。两次采样间隔太长视为停下。
 */
export declare function upwardVelocity(previous: ScrollSample | null, next: ScrollSample): number;
/**
 * 该不该现在补更早的一页。scrollTop 是离内容顶部的距离（顶部那条占位也算在
 * 里面，差几十像素不影响判断）；viewportHeight ≤ 0（还没量到）时不补。
 */
export declare function shouldPrefetchEarlier(input: {
    scrollTop: number;
    viewportHeight: number;
    /** upwardVelocity 的结果。 */
    velocity: number;
}): boolean;
/** 锚定用到的行字段（虚拟列表的行）。offset 相对内容容器顶边。 */
export type AnchorRow = {
    rowKey: string;
    offset: number;
    height: number;
};
/** 视口顶边上那一行 + 它的顶边离视口顶边多远（可为负：行的上半截在视口外）。 */
export type TopAnchor = {
    rowKey: string;
    delta: number;
};
/**
 * 找视口顶边上那一行：第一条下边缘越过视口顶边的行。contentTop 是内容容器顶边
 * 在滚动坐标里的位置（容器上面还有内边距与「更早的消息」占位）。
 */
export declare function findTopAnchor(rows: readonly AnchorRow[], scrollTop: number, contentTop: number): TopAnchor | null;
/**
 * 插入之后把锚定行放回原来的距离上：返回新的 scrollTop；锚定行已经不在了
 * （整体替换 / 折叠组重组换了键）时返回 null，调用方退回旧的补偿方式。
 */
export declare function scrollTopForAnchor(rows: readonly AnchorRow[], anchor: TopAnchor, contentTop: number): number | null;
