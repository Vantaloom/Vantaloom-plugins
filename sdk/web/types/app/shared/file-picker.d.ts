import "cordis"
export declare const FILE_PICKER_SERVICE = "filePicker";
export interface FilePickerFilter {
    label: string;
    /** 扩展名（不带点）；["*"] = 全部文件。 */
    extensions: readonly string[];
}
export interface FilePickerOptions {
    mode: "folder" | "file";
    /** 能不能一次选好几个（Ctrl / Shift 点选）。 */
    multiple?: boolean;
    /** 弹窗的名字（读屏用、记活动用）。 */
    title?: string;
    /** 确定按钮上的字；默认「打开」。 */
    okLabel?: string;
    /** 先停在哪台机器（多机互联的机器 id）；不给 = 本机。 */
    machine?: string;
    /** 先停在哪个目录；不给 = 那台机器的主文件夹。 */
    path?: string;
    /** 文件模式下右下角的类型筛选；第一个是默认的。 */
    filters?: readonly FilePickerFilter[];
}
export interface FilePickerResult {
    /** 机器 id（本机是 local）。 */
    machine: string;
    machineName: string;
    paths: string[];
}
export interface FilePickerService {
    /** 打开弹窗；选好了给回结果，取消给 null。同时只开一个：前一个没关时它先按取消结束。 */
    open(options: FilePickerOptions): Promise<FilePickerResult | null>;
}
declare module "cordis" {
    interface Context {
        filePicker: FilePickerService;
    }
}
export declare function useFilePicker(): FilePickerService | undefined;
