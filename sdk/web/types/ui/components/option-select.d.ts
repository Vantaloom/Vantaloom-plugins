import * as React from "react";
export interface OptionSelectOption {
    value: string;
    label: React.ReactNode;
    disabled?: boolean;
}
/** 按选项数组画的下拉框（Radix Select）。选项的值可以是空字符串；`value` 不在选项里时显示 `placeholder`。 */
declare function OptionSelect({ value, onValueChange, options, placeholder, disabled, size, className, contentClassName, id, "aria-label": ariaLabel, }: {
    value: string;
    onValueChange: (value: string) => void;
    options: OptionSelectOption[];
    placeholder?: string;
    disabled?: boolean;
    /**
     * 触发器尺寸，与 SelectTrigger 同义：默认 h-8，"sm" 是 h-7。
     * 密集行里（与 h-7 输入框、size-7 图标按钮并排）必须用 "sm"，否则那一行
     * 会被下拉撑高 4px。高度写在 SelectTrigger 的 `data-[size=…]` 变体里，
     * 单靠 className 传 `h-7` 压不过它（变体选择器特异性更高），所以要有这个 prop。
     */
    size?: "sm" | "default";
    className?: string;
    contentClassName?: string;
    id?: string;
    "aria-label"?: string;
}): React.JSX.Element;
export { OptionSelect };
