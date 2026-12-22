import * as React from "react";
type IconProps = {
    className?: string;
};
type FileIcon = React.ComponentType<IconProps>;
/** 这个文件名用哪个图标组件（认不出就是灰色纸页）。 */
export declare function fileTypeIcon(name: string): FileIcon;
export declare function FileTypeIcon({ name, className }: IconProps & {
    name: string;
}): React.JSX.Element;
export declare function FolderTypeIcon({ name, open, className }: IconProps & {
    name: string;
    open?: boolean;
}): React.JSX.Element;
export {};
