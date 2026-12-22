import type { FitAddon } from "@xterm/addon-fit";
import type { SearchAddon } from "@xterm/addon-search";
import type { WebLinksAddon } from "@xterm/addon-web-links";
import type { ITheme, ITerminalOptions, Terminal } from "@xterm/xterm";
import * as React from "react";
type TerminalTabStatus = "idle" | "running" | "success" | "error";
type TerminalTabSession = {
    id: string;
    title: string;
    shell?: string;
    cwd?: string;
    status?: TerminalTabStatus;
    closable?: boolean;
    disabled?: boolean;
    aiControlled?: boolean;
    controller?: string;
    initialOutput?: string | string[];
    /** 连续性快照捕获时的行列（0.15.25）：快照必须按同尺寸还原——SerializeAddon
     *  的输出进不同尺寸的终端会被重新硬折行，alt-screen TUI 内容直接碎掉。 */
    initialSize?: {
        cols: number;
        rows: number;
    };
    options?: Partial<ITerminalOptions>;
};
type TerminalTabSurfaceApi = {
    terminal: Terminal;
    fitAddon?: FitAddon;
    searchAddon?: SearchAddon;
    webLinksAddon?: WebLinksAddon;
    fit: () => void;
    focus: () => void;
    clear: () => void;
    write: (data: string, callback?: () => void) => void;
    writeln: (data: string) => void;
    /** Serialize the full screen+scrollback state (SerializeAddon) — the basis of
     *  remount continuity: a snapshot restores instantly instead of replaying the
     *  raw byte history through the parser. */
    serialize: () => string;
};
type TerminalTabSurfaceLabels = {
    loading: React.ReactNode;
};
type TerminalTabSurfaceProps = Omit<React.HTMLAttributes<HTMLDivElement>, "onResize"> & {
    initialOutput?: string | string[];
    /** initialOutput（连续性快照）捕获时的行列——写入前先 resize 到它。 */
    initialSize?: {
        cols: number;
        rows: number;
    };
    data?: string | string[];
    dataKey?: React.Key;
    options?: Partial<ITerminalOptions>;
    readOnly?: boolean;
    autoFocus?: boolean;
    localEcho?: boolean;
    onData?: (data: string) => void;
    onResize?: (size: {
        cols: number;
        rows: number;
    }) => void;
    onReady?: (api: TerminalTabSurfaceApi) => void;
    /** Called synchronously right BEFORE the xterm instance is disposed (surface
     *  unmount). The only moment a continuity snapshot can be captured: React
     *  cleans up children first, so by the time a parent's cleanup runs the
     *  terminal is already gone. */
    onBeforeDispose?: (api: TerminalTabSurfaceApi) => void;
    labels?: Partial<TerminalTabSurfaceLabels>;
    terminalClassName?: string;
};
declare function createTerminalTheme(element: HTMLElement): ITheme;
declare function TerminalTabSurface({ initialOutput, initialSize, data, dataKey, options, readOnly, autoFocus, localEcho, onData, onResize, onReady, onBeforeDispose, labels: labelsProp, className, terminalClassName, ...props }: TerminalTabSurfaceProps): React.JSX.Element;
export { TerminalTabSurface, createTerminalTheme, type TerminalTabSession, type TerminalTabStatus, type TerminalTabSurfaceApi, type TerminalTabSurfaceLabels, type TerminalTabSurfaceProps, };
