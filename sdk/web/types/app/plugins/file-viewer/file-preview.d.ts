import * as React from "react";
import type { FileContent } from "@vantaloom/plugin-sdk/plugins/workspace-files/api";
/** 一份内容按预览器画（path 只用来认类型，可以就是文件名）。放在一个会滚动的容器里。 */
export declare function FilePreview({ path, content, raw }: {
    path: string;
    content: FileContent;
    raw?: boolean;
}): React.JSX.Element;
