import type { TerminalConversationChange } from "./contract";
export declare const TERMINAL_SESSIONS_SERVICE = "terminalSessions";
/** running 在跑 · exited 正常结束 · failed 异常退出 · lost 终端核心重启过，进程没了（遗体还在）。 */
export type TerminalStatus = "running" | "exited" | "failed" | "lost";
export interface TerminalSession {
    id: string;
    /** 所属会话（有序、不重复）：空 = 用户终端；非空 = 智能体终端（这些会话的侧边栏里有它）。 */
    conversationIds: readonly string[];
    /** 用户起的名字；空 = 用自动的名字。 */
    name?: string;
    /** 自动的名字（跑着的 shell / 程序）。 */
    autoName: string;
    /** 工作目录（完整路径）。 */
    cwd: string;
    /** shell 程序名（pwsh / bash）。 */
    shell: string;
    /** 在哪台机器上（多机互联给的；不给 = 本机）。 */
    machine?: string;
    /** 那台机器的名字（不是本机时列表里标出来）。 */
    machineName?: string;
    /** 启动时跑的命令；空 = 只开一个 shell。 */
    command?: string;
    /** 最初那条命令：开的时候带了命令就是它，否则是在里面敲的第一条。重新拉起时敲在提示符后面（不回车）。 */
    firstCommand?: string;
    status: TerminalStatus;
    exitCode?: number;
    os: "windows" | "linux" | "darwin";
    /** 第几次拉起：重新拉起换一代（画面重挂，上一代的屏幕留在新一代的最上面）。 */
    generation: number;
}
export interface TerminalCreateOptions {
    cwd?: string;
    command?: string;
    name?: string;
    /** 从哪个工作根的哪个目录起步（文件浏览器里「在这里打开终端」）：工作根 id + 相对路径。 */
    root?: string;
    dir?: string;
    /** 用哪个终端（shells() 里的 id）；不给 = 那台机器默认的。 */
    shell?: string;
    /** 开在哪台机器上（多机互联的机器 id）；不给 = 本机。 */
    machine?: string;
    machineName?: string;
}
export type { TerminalConversationChange } from "./contract";
/** 一台机器上能用的一种终端（PowerShell 7、Windows PowerShell 5.1、命令提示符、Git Bash、zsh…）。 */
export interface TerminalShell {
    id: string;
    label: string;
    /** 程序名（pwsh / powershell / cmd / bash / zsh）。 */
    program: string;
}
export interface TerminalSessionsService {
    /** 会话的元信息变了就通知（useSyncExternalStore 用）；输出不走这里，走 onOutput。 */
    subscribe(listener: () => void): () => void;
    /** 同一个会话没变时每次给同一个对象。 */
    get(id: string): TerminalSession | undefined;
    /** 所有终端，先开的在前（同一份数据每次给同一个数组）。 */
    list(): readonly TerminalSession[];
    /**
     * 一台机器上能用的终端：不给 = 本机；给多机互联的机器（os 是 GOOS/GOARCH，仿真按它猜；真后端问那台机器）。
     * 同一台机器每次给同一个数组。
     */
    shells(machine?: {
        id: string;
        os?: string;
    }): readonly TerminalShell[];
    /** 这台机器上次取终端类型失败的原因；"" = 没失败（还在取或已取到）。 */
    shellsError(machine?: {
        id: string;
    }): string;
    /** 失败后再取一次（菜单里的「重试」）。 */
    retryShells(machine?: {
        id: string;
    }): void;
    /** conversationId 给 "" = 用户终端（左轨「终端」）；给会话 id = 那个会话的智能体终端。 */
    create(conversationId: string, options?: TerminalCreateOptions): TerminalSession;
    /** 这一代到现在的屏幕（有上限）：画面先用它画上，再接着收 onOutput。 */
    screen(id: string): string;
    onOutput(id: string, listener: (data: string) => void): () => void;
    write(id: string, data: string): void;
    resize(id: string, cols: number, rows: number): void;
    /**
     * 重新拉起（跑着的就先结束它）：上一代的屏幕原样留在上面，新 shell 接在下面，提示符后面敲好 firstCommand（不回车）。
     */
    restart(id: string): void;
    /** 结束这个终端（进程一起结束，从清单里拿掉）。只有这一个入口会关终端。 */
    close(id: string): void;
    /** 改名；空串 = 恢复自动的名字。 */
    rename(id: string, name: string): void;
    /**
     * 改所属会话（L62）：立刻生效，终端核心确认后以它为准；失败时改回、提示原因并 reject（删会话前的「移出」靠它判断能不能删）。
     */
    updateConversations(id: string, change: TerminalConversationChange): Promise<void>;
    /** 拖进 / 粘贴进来的文件：存到跑终端的那台机器上，给回它的完整路径。 */
    drop(id: string, file: File): Promise<string>;
}
declare module "cordis" {
    interface Context {
        terminalSessions: TerminalSessionsService;
    }
}
export { applyConversationChange, isAgentTerminal, isLive, terminalBelongsTo, terminalName } from "./contract";
export declare function statusLabel(status: TerminalStatus): string;
export declare function useTerminalSessions(): TerminalSessionsService;
/**
 * 一台机器的终端类型（新建终端菜单用）：取到或失败都会刷新。不给 machine = 本机。
 * error 非空 = 取失败了（原样是后端的原因），retry 再取一次。
 */
export declare function useMachineShells(machine?: {
    id: string;
    os?: string;
}): {
    shells: readonly TerminalShell[];
    error: string;
    retry: () => void;
};
export declare function useTerminalSession(id: string | undefined): TerminalSession | undefined;
