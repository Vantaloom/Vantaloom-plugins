import type { TerminalCreateOptions } from "@vantaloom/plugin-sdk/plugins/terminal-sessions/api";
export declare const TERMINAL_STATION_SEAMS: {
    /** 左轨「终端」的内侧栏面板。props: 无 */
    readonly panel: "terminal-station.panel";
    /** 主画布的终端页（一个终端，或一组分屏）。props: { route: string } */
    readonly stage: "terminal-station.stage";
    /**
     * 「新建终端」下拉菜单（左栏标题行的加号、分屏里的「新终端」子菜单）的内容：一项项 DropdownMenuItem（可以有子菜单），
     * 选了调 open(…) 开一个。props: NewTerminalMenuProps
     */
    readonly newMenu: "terminal-station.new-menu";
};
export interface NewTerminalMenuProps {
    /** 开一个终端（选了哪个终端 / 哪台机器写在 options 里）。 */
    open: (options: TerminalCreateOptions) => void;
}
