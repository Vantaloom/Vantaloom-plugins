import * as React from "react";
interface NumberInputBase {
    /** 没有数值是 null。 */
    value: number | null;
    min?: number;
    max?: number;
    /** 方向键一次加减多少，缺省 1。 */
    step?: number;
    /** 能不能带小数，缺省只收整数。 */
    allowDecimal?: boolean;
    /** 不足几位时前面补零（时间的 09）。 */
    minDigits?: number;
    /** 单位，写在框里数字的右边。 */
    unit?: string;
    /** 失焦或回车时发现不合格，用来说明取值范围。 */
    onInvalid?: () => void;
    disabled?: boolean;
    placeholder?: string;
    id?: string;
    /** 外框的类名：宽度、高度（缺省 h-8）、对齐（缺省靠右）。 */
    className?: string;
    "aria-label"?: string;
}
/** 给 false 表示没存上，框回到 `value`。 */
type Saved = void | boolean | Promise<void | boolean>;
interface RequiredNumber {
    allowEmpty?: false;
    onValueChange?: (value: number) => void;
    onCommit?: (value: number) => Saved;
}
interface OptionalNumber {
    /** 可以清空，清空时给 null。 */
    allowEmpty: true;
    onValueChange?: (value: number | null) => void;
    onCommit?: (value: number | null) => Saved;
}
export type NumberInputProps = NumberInputBase & (RequiredNumber | OptionalNumber);
declare function NumberInput(props: NumberInputProps): React.JSX.Element;
export { NumberInput };
