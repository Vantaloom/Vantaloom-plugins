import * as React from "react";
declare const TONES: {
    default: string;
    /** 暂停。 */
    muted: string;
    destructive: string;
};
/** 进度条。`value` 没有、或者 `max` 是 0（还不知道总量）时是不确定进度，一段条循环滑过。 */
declare function Progress({ value, max, tone, className, ...props }: Omit<React.ComponentProps<"div">, "children" | "role" | "aria-label"> & {
    value?: number | null;
    max?: number;
    tone?: keyof typeof TONES;
    /** 在做什么，念给读屏软件。 */
    "aria-label": string;
}): React.JSX.Element;
export { Progress };
