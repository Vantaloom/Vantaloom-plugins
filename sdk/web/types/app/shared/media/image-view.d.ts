export interface Size {
    width: number;
    height: number;
}
export interface Insets {
    top: number;
    right: number;
    bottom: number;
    left: number;
}
export interface Point {
    x: number;
    y: number;
}
export interface Rect {
    left: number;
    top: number;
    width: number;
    height: number;
}
export interface ImageView {
    /** 适应框（scale 不用，按框实时算——面板变大变小时跟着变）。 */
    fit: boolean;
    scale: number;
    x: number;
    y: number;
    /** 顺时针角度，只增不减（270° 再转是 360°，不倒着转回 0°）。 */
    rotation: number;
}
/** 框：舞台扣掉留白；cx / cy 是框中心相对舞台中心的偏移。 */
export interface Frame extends Size {
    cx: number;
    cy: number;
}
/** 一次计算要的东西：图片原始尺寸与框。 */
export interface ViewGeometry {
    natural: Size;
    frame: Frame;
}
export declare const INITIAL_VIEW: ImageView;
/** 放大封顶 1600%。 */
export declare const MAX_SCALE = 16;
/** 按钮 / 按键的缩放阶梯。 */
export declare const ZOOM_STEPS: readonly number[];
/** 方向键平移一步。 */
export declare const PAN_STEP = 80;
export declare function frameOf(stage: Size, insets: Insets): Frame;
/** 0–3：转了几个 90°。 */
export declare function quarterTurns(rotation: number): number;
export declare function rotatedSize(natural: Size, rotation: number): Size;
/** 适应比例：整张放进框里，但不超过 100%（小图放大只会糊）。量不出尺寸时是 1。 */
export declare function fitScale(frame: Size, natural: Size, rotation: number): number;
/** 现在显示的比例。 */
export declare function displayScale(view: ImageView, geometry: ViewGeometry): number;
/** 缩放的范围：最小就是适应（再小只是缩进空白里），最大 1600%。 */
export declare function clampScale(scale: number, fit: number): number;
export declare function clampOffset(view: ImageView, geometry: ViewGeometry, scale?: number): Point;
/** 图比框大（至少一个方向）：能拖。 */
export declare function isPannable(view: ImageView, geometry: ViewGeometry): boolean;
/**
 * 缩放到 target。anchor 是框里不动的那一点（相对框中心）；不给就是框中心。到了适应（或更小）就回到适应状态。
 */
export declare function zoomTo(view: ImageView, target: number, anchor: Point | null, geometry: ViewGeometry): ImageView;
/** 阶梯上的下一档（direction 1 放大、-1 缩小）；缩小越过适应就是适应，放大到顶就是 1600%。 */
export declare function stepScale(current: number, direction: 1 | -1, fit: number): number;
/** 按钮 / 按键缩放一档（以框中心为准）。 */
export declare function stepZoom(view: ImageView, direction: 1 | -1, geometry: ViewGeometry): ImageView;
export declare function canZoomOut(view: ImageView, geometry: ViewGeometry): boolean;
export declare function canZoomIn(view: ImageView, geometry: ViewGeometry): boolean;
/** 双击放大到的比例：至少 100%，至少是适应的两倍（小图适应就是 100%，双击到 200%）。 */
export declare function doubleClickScale(fit: number): number;
/** 双击：适应时以双击处为中心放大（doubleClickScale）；已放大时回到适应。 */
export declare function toggleZoomAt(view: ImageView, anchor: Point, geometry: ViewGeometry): ImageView;
/**
 * 一次滚轮事件的缩放倍数。按行 / 按页滚的换算成像素；捏合（Ctrl + 滚轮，触控板）每次的量小，单独一档速率；
 * 一次最多 ×1.5 / ÷1.5（鼠标一格约 ×1.22）。
 */
export declare function wheelZoomFactor(deltaY: number, deltaMode: number, pinch: boolean, pageHeight?: number): number;
/** 平移（屏幕方向的位移），夹在边缘以内；拖不动（适应 / 图比框小）时原样返回。 */
export declare function panBy(view: ImageView, dx: number, dy: number, geometry: ViewGeometry): ImageView;
/** 顺时针转 90°：角度累加；回到框中心；放大着的保留比例（夹进新的范围），适应的按转过的尺寸重新适应。 */
export declare function rotateView(view: ImageView, geometry: ViewGeometry): ImageView;
/** 图片现在在舞台里占的矩形（舞台左上角为原点；旋转过的按转过的外框）。 */
export declare function imageRect(view: ImageView, geometry: ViewGeometry, stage: Size): Rect;
export declare function rectContains(rect: Rect, point: Point): boolean;
/** 舞台坐标的一点 → 相对框中心（缩放的锚点用）。 */
export declare function anchorInFrame(point: Point, stage: Size, frame: Frame): Point;
/** 光标：拖着时抓紧、能拖时抓手、双击能放大时放大镜，其余默认。 */
export declare function viewCursor(view: ImageView, geometry: ViewGeometry, dragging: boolean): "grabbing" | "grab" | "zoom-in" | "default";
/**
 * 灯箱从缩略图长出来 / 缩回去的那一下（C3）：把图片现在的矩形 to 变到缩略图的矩形 from 要的平移与缩放（以图片中心为原点，按宽度比）。
 * from 不可见（宽 0、整个在视口外）时给 undefined，调用方改用原地淡入淡出。
 */
export declare function originTransform(from: Rect, to: Rect, viewport: Size): {
    x: number;
    y: number;
    scale: number;
} | undefined;
