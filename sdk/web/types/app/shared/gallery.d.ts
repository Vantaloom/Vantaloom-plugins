import * as React from "react";
type IconComponent = React.ComponentType<{
    className?: string;
}>;
declare const GLYPH_SIZE: {
    readonly sm: {
        readonly box: "size-7 rounded-md";
        readonly icon: "size-3.5";
    };
    readonly md: {
        readonly box: "size-8 rounded-lg";
        readonly icon: "size-4";
    };
    readonly lg: {
        readonly box: "size-10 rounded-xl";
        readonly icon: "size-5";
    };
    readonly xl: {
        readonly box: "size-14 rounded-2xl";
        readonly icon: "size-7";
    };
};
/** 插件的图标块：市场插件有自己的色相（一眼认出是谁），工作台自带的用中性灰。 */
export declare function PluginGlyph({ icon: Icon, hue, size, className, }: {
    icon: IconComponent;
    hue?: number;
    size?: keyof typeof GLYPH_SIZE;
    className?: string;
}): React.JSX.Element;
/** 一排类别（插件市场与已安装插件共用）：圆角胶囊，名字后面一个灰色的数，选中的加底色。 */
export declare function CategoryChips<T extends string>({ options, value, onChange, label, }: {
    options: ReadonlyArray<{
        value: T;
        label: string;
        count: number;
    }>;
    value: T;
    onChange: (value: T) => void;
    label: string;
}): React.JSX.Element;
/** 搜索框旁边的按钮：和大搜索框一样高（40px），带字的或只有图标的。 */
export declare const ToolbarButton: React.ForwardRefExoticComponent<Omit<Omit<React.DetailedHTMLProps<React.ButtonHTMLAttributes<HTMLButtonElement>, HTMLButtonElement>, "title"> & {
    icon: React.ComponentType<{
        className?: string;
    }>;
    busy?: boolean;
    hint?: string;
}, "ref"> & React.RefAttributes<HTMLButtonElement>>;
/** 表格行尾的小图标按钮（检查更新、钉住、设置）：没有这个动作时留一个同宽的空位，各行的按钮才对得齐。 */
export declare function RowIconButton({ icon: Icon, label, onClick, active, busy, absent, }: {
    icon: React.ComponentType<{
        className?: string;
    }>;
    label: string;
    onClick?: () => void;
    active?: boolean;
    busy?: boolean;
    absent?: boolean;
}): React.JSX.Element;
/** 搜索框：有字时右边一个清空，Esc 先清空（不连带关掉弹窗）。 */
export declare function SearchField({ value, onChange, placeholder, size, autoFocus, className, }: {
    value: string;
    onChange: (value: string) => void;
    placeholder: string;
    size?: "md" | "lg";
    autoFocus?: boolean;
    className?: string;
}): React.JSX.Element;
/** 关键字匹配：大小写不敏感，空格分开的每个词都要命中。 */
export declare function matchesQuery(query: string, ...fields: ReadonlyArray<string | undefined>): boolean;
/** 卡片网格：容器查询按宽度排一到三列（外面要有 @container）。 */
export declare function GalleryGrid({ children }: {
    children: React.ReactNode;
}): React.JSX.Element;
/**
 * 一张卡片：左上图标块，名字 + 一行出处，右上一个动作（装 / 已安装…），下面一句话，再下面一行小字信息。整张点开详情。
 * action 里的按钮自己 stopPropagation，免得点按钮也开了详情。
 */
export interface GalleryCardProps extends Omit<React.ComponentProps<"div">, "title"> {
    glyph: React.ReactNode;
    title: string;
    byline?: React.ReactNode;
    action?: React.ReactNode;
    summary: string;
    meta?: React.ReactNode;
    onOpen: () => void;
}
/** 卡片本身转发 ref 与其余属性：外面可以套右键菜单（ContextMenuTrigger asChild）。 */
export declare const GalleryCard: React.ForwardRefExoticComponent<Omit<GalleryCardProps, "ref"> & React.RefAttributes<HTMLDivElement>>;
export {};
