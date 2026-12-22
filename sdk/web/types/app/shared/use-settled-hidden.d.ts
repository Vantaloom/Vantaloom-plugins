/**
 * 藏起来、并且藏了 delayMs（收起过渡走完）以后才为真；一露面立刻为假。一开始就藏着 = 直接为真。
 *
 * 给「收起的东西还挂着」用：过渡走完以后要么不再渲染它（折叠的分组），要么给它 `content-visibility: hidden`
 * （常驻的侧栏：节点、滚动位置都留着，浏览器不再给它算样式和布局）。压测里几千个会话的侧栏就是几万个
 * 节点，藏着也要每帧陪主画布一起重算样式。
 */
export declare function useSettledHidden(hidden: boolean, delayMs: number): boolean;
