export declare function ToolRunElapsed({ startedAtMs, running, phase, className, }: {
    startedAtMs?: number;
    /** 只在 running 时走计时；false 时整个不渲染（完成行不留残标）。 */
    running: boolean;
    phase?: string;
    className?: string;
}): import("react/jsx-runtime").JSX.Element | null;
