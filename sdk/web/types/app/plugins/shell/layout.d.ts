import "cordis"
import { type Context, Service, type ShellSnapshot } from "@vantaloom/workbench-kernel";
export declare const SHELL_LAYOUT_SERVICE = "shellLayout";
/** 左内侧边栏固定展开时占的宽度。 */
export declare const INNER_SIDEBAR_WIDTH = 300;
/** 主画布与右轨 / 伴随卡片之间、主画布与底边之间的缝。 */
export declare const STAGE_GAP = 6;
/** 主画布至少要留的宽度（里面的视图按这个宽度排）。 */
export declare const STAGE_MIN_WIDTH = 360;
export interface ShellLayoutPlan {
    /** 左轨与右轨之间那一行的宽度（量到之前按窗口宽度估；0 = 不知道，一律当放得下）。 */
    frameWidth: number;
    /** 左内侧边栏固定展开放得下（不管现在有没有固定）。 */
    innerSidebarFits: boolean;
    /** 左内侧边栏现在停靠着占位。 */
    innerSidebarDocked: boolean;
    /** 伴随卡片停靠放得下（不管现在开没开）。 */
    companionFits: boolean;
    /** 伴随卡片现在停靠着占位。 */
    companionDocked: boolean;
    /** 伴随卡片停靠时的宽度（用户的宽度，按空间夹过）。 */
    companionWidth: number;
    /** 伴随卡片停靠时最宽多宽（拖缝的上限）。 */
    companionMaxWidth: number;
    /** 伴随卡片叠放时的宽度。 */
    companionOverlayWidth: number;
    /** 主画布里面的宽度（动画走完以后的目标值）。 */
    stageWidth: number;
    /**
     * 伴随卡片不占位时主画布里面的宽度。标签页区按比例算宽度用它：伴随卡片开合不改变标签页的宽度，
     * 挤的时候先挤对话。
     */
    stageBaseWidth: number;
    /**
     * 主画布里的东西判断放不放得下用的宽度：开着的伴随卡片、固定着的左内侧边栏都按占位算，哪怕它们此刻
     * 放不下叠起来了——让过位的不会因为后面的让位又跳回来。
     */
    stageBudgetWidth: number;
}
/** 纯计算：外框状态 + 那一行的宽度 → 布局计划。 */
export declare function computeShellLayout(shell: ShellSnapshot, frameWidth: number, companionDragWidth?: number | null): ShellLayoutPlan;
/**
 * 主画布里的一块东西（比如对话旁边的标签页区）要并排至少 minWidth 宽，放不放得下。按 stageBudgetWidth 判
 * （开着 / 固定着的都按占位算，缩窄时不跳回来）；还没量到宽度时当放得下。别拿宽度 > 0 当「量到了」——
 * 窗口窄的时候预算宽度本来就可能是 0 或负数（2026-12-01 实锤：这样判，缩到 725 左右标签页又弹回来）。
 */
export declare function stageFits(plan: ShellLayoutPlan, minWidth: number): boolean;
export declare class ShellLayoutService extends Service {
    static provide: string;
    private frameWidth;
    private companionDragWidth;
    private plan;
    private listeners;
    constructor(ctx: Context);
    subscribe: (listener: () => void) => (() => void);
    getPlan: () => ShellLayoutPlan;
    /** 外框量到的那一行宽度（窗口变了、左右轨出现 / 消失时）。 */
    setFrameWidth: (width: number) => void;
    /** 正在拖的伴随卡片宽度（拖动中别的区域也跟着判；松手传 null，宽度由内核记住）。 */
    setCompanionDragWidth: (width: number | null) => void;
    private compute;
    private update;
}
declare module "cordis" {
    interface Context {
        shellLayout: ShellLayoutService;
    }
}
/** 整份布局计划（窗口宽度一变就重渲染；只要一两个值时用 useShellLayoutValue）。 */
export declare function useShellLayout(): ShellLayoutPlan;
/** 计划里的一个值（数字 / 布尔）：只在它变了时重渲染。 */
export declare function useShellLayoutValue<T extends string | number | boolean>(select: (plan: ShellLayoutPlan) => T): T;
