import * as React from "react";
declare function LineChevron({ open }: {
    open: boolean;
}): import("react/jsx-runtime").JSX.Element;
type FlowLineButtonProps = Omit<React.ButtonHTMLAttributes<HTMLButtonElement>, "onClick" | "children" | "type"> & {
    /** 有详细内容可下拉。 */
    expandable: boolean;
    open?: boolean;
    onToggle?: () => void;
    /** 不是下拉，而是点了去别处（打开任务面板之类）。 */
    onActivate?: () => void;
    /** 跟在这一行后面、自己能点的东西（命令改了哪些文件的「+N −M」）：放在按钮外面，按钮里不能再套按钮。 */
    trailing?: React.ReactNode;
    children: React.ReactNode;
};
declare function FlowLineButton({ expandable, open, onToggle, onActivate, trailing, className, children, ...rest }: FlowLineButtonProps): import("react/jsx-runtime").JSX.Element;
export { FlowLineButton, LineChevron };
