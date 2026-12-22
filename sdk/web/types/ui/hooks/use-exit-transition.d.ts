export type ExitTransitionPhase = "open" | "exiting" | "closed";
/**
 * 让一个「按条件挂载」的元素在条件变假后再活 `exitMs` 毫秒，好把退场动画放完
 * （D1：composer 上方的停靠面板 / 提示条）。
 *
 * 返回三个阶段：`open`（条件为真）→ `exiting`（刚变假，元素还在、播退场）→
 * `closed`（可以卸载）。退场途中条件又变真 ⇒ 直接回 `open`，退场计时作废。
 *
 * 阶段切换用「渲染期比对上一次 open」的写法（React 文档的 storing-previous-
 * render 模式），不在渲染期读 ref。系统开了减少动态 ⇒ 不等计时，下一帧就关。
 */
export declare function useExitTransition(open: boolean, exitMs?: number): ExitTransitionPhase;
/**
 * 同上，外加一个 `finish`：退场动画真的放完时（`animationend`）由调用方喊一声，
 * 立刻关。计时器这时只是兜底（`fallbackMs`，默认 3 倍时长）——主线程正忙的时候
 * （提交后整页在重渲染）CSS 动画会晚几帧才开始，按固定 150ms 卸载会把淡出拦腰
 * 截断，看起来就是「啪」一下没了（#101 实测：淡到 0.48 被卸掉）。
 */
export declare function useExitTransitionWithEnd(open: boolean, exitMs?: number, fallbackMs?: number): {
    phase: ExitTransitionPhase;
    finish: () => void;
};
