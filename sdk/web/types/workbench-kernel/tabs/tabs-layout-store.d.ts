export interface TabsLayoutSnapshot {
    /** 右侧标签页区开着。 */
    open: boolean;
    /** 标签页区铺满主画布（对话收起）。 */
    maximized: boolean;
    /**
     * 标签页区的宽度占主画布的比例（拖分隔线改，记住）。比的是「伴随卡片不占位时」的主画布宽度：
     * 右侧卡片开合不改变标签页的宽度，挤的时候先挤对话。
     */
    ratio: number;
    /**
     * 标签页区和对话并排放得下（对话视图按主画布宽度算好告诉内核，setFits；不记住）。放不下时标签页区
     * 自动收起；这时「打开」= 叠在对话上临时看（peek），指针移走就收，窗口够宽了自动并排回来。
     */
    fits: boolean;
    /** 放不下时正叠在对话上显示着（不记住）。 */
    peek: boolean;
}
export declare const TABS_DEFAULT_RATIO = 0.44;
/** 要记住的那几样（开着、铺满、宽度比例）。core.tabs 把它存在后端界面状态里，开局与别的窗口改了时经 restoreLayout 回填。 */
export type TabsPersistedLayout = Pick<TabsLayoutSnapshot, "open" | "maximized" | "ratio">;
export declare class TabsLayoutStore {
    private layout;
    private readonly onChange;
    private readonly log;
    constructor(options: {
        onChange: () => void;
        log: (message: string) => void;
    });
    getLayout(): TabsLayoutSnapshot;
    paneShown(): boolean;
    setPaneOpen(open: boolean): void;
    togglePane(): void;
    setMaximized(maximized: boolean): void;
    toggleMaximized(): void;
    setFits(fits: boolean): void;
    setPeek(peek: boolean): void;
    setRatio(ratio: number): void;
    /** 回填记住的布局（不记活动日志；放不下时照旧收起 / 叠放）。 */
    restore(saved: TabsPersistedLayout): void;
    private patch;
}
