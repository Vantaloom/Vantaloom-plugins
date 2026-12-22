import * as React from "react";
import { type NewTabPageProps } from "./extension-points";
/** 分区标题。 */
export declare function NewTabSectionTitle({ children }: {
    children: React.ReactNode;
}): React.JSX.Element;
/** 键帽（参考图里 16px 高）。 */
export declare function NewTabKbd({ children }: {
    children: React.ReactNode;
}): React.JSX.Element;
/** 分区末尾「还有 N 个」：点开在原地展开其余的（250ms），再点收起。 */
export declare function MoreToggle({ hidden, open, onToggle, }: {
    hidden: number;
    open: boolean;
    onToggle: () => void;
}): React.JSX.Element | null;
/** 新标签页里可选的一行（工具 / PR）：键盘上下走、悬停底色；置灰项不参与键盘焦点流。 */
export declare const NewTabRow: React.ForwardRefExoticComponent<Omit<React.DetailedHTMLProps<React.ButtonHTMLAttributes<HTMLButtonElement>, HTMLButtonElement>, "ref"> & React.RefAttributes<HTMLButtonElement>>;
export declare function DefaultNewTabPage({ groupId, active }: NewTabPageProps): React.JSX.Element;
