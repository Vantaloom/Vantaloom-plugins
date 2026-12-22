import * as React from "react";
type IconType = React.ComponentType<{
    className?: string;
}>;
/** 菜单（和子菜单）内容的宽度：跟着内容走、不换行，太长的名字在项里自己截断。 */
export declare const MENU_CONTENT_CLASS = "w-max min-w-48 max-w-96 whitespace-nowrap";
/** 右侧方形勾选框（多选）。 */
export declare function MenuCheckBox({ checked }: {
    checked: boolean;
}): React.JSX.Element;
/** 右侧开关（是 / 否的设置）。 */
export declare function MenuSwitch({ checked }: {
    checked: boolean;
}): React.JSX.Element;
/** 项右边的当前值 / 个数（不是默认值时蓝色）。 */
export declare function MenuValue({ children, accent }: {
    children: React.ReactNode;
    accent?: boolean;
}): React.JSX.Element;
export interface MenuChoiceOption<T extends string = string> {
    value: T;
    label: string;
    icon?: IconType;
    /** 悬停提示（要解释的话放这里，不放副标题）。 */
    title?: string;
    disabled?: boolean;
}
/** 下拉菜单用的一套。 */
export declare const Menu: {
    SectionLabel: ({ children, action, }: {
        children: React.ReactNode;
        action?: {
            label: string;
            onClick: () => void;
            disabled?: boolean;
        };
    }) => React.JSX.Element;
    SwitchItem: ({ icon, label, checked, onCheckedChange, disabled, title, }: {
        icon?: IconType;
        label: React.ReactNode;
        checked: boolean;
        onCheckedChange: (checked: boolean) => void;
        disabled?: boolean;
        title?: string;
    }) => React.JSX.Element;
    CheckItem: ({ icon, label, checked, onCheckedChange, count, extra, disabled, title, className, }: {
        icon?: IconType;
        label: React.ReactNode;
        checked: boolean;
        onCheckedChange: (checked: boolean) => void;
        count?: number;
        extra?: React.ReactNode;
        disabled?: boolean;
        title?: string;
        className?: string;
    }) => React.JSX.Element;
    ChoiceItem: ({ icon, label, value, selected, onSelect, closeOnSelect, disabled, title, }: {
        icon?: IconType;
        label: React.ReactNode;
        value?: React.ReactNode;
        selected: boolean;
        onSelect: () => void;
        closeOnSelect?: boolean;
        disabled?: boolean;
        title?: string;
    }) => React.JSX.Element;
    SubTrigger: ({ icon, label, value, accent, disabled, title, }: {
        icon?: IconType;
        label: React.ReactNode;
        value?: React.ReactNode;
        accent?: boolean;
        disabled?: boolean;
        title?: string;
    }) => React.JSX.Element;
    ChoiceSub: <T extends string>({ icon, label, options, value, onChange, defaultValue, disabled, title, }: {
        icon?: IconType;
        label: React.ReactNode;
        options: readonly MenuChoiceOption<T>[];
        value: T;
        onChange: (value: T) => void;
        /** 给了就在不等于它时把触发项标蓝。 */
        defaultValue?: T;
        disabled?: boolean;
        title?: string;
    }) => React.JSX.Element;
};
/** 右键菜单用的一套（长得一样）。 */
export declare const ContextMenuKit: {
    SectionLabel: ({ children, action, }: {
        children: React.ReactNode;
        action?: {
            label: string;
            onClick: () => void;
            disabled?: boolean;
        };
    }) => React.JSX.Element;
    SwitchItem: ({ icon, label, checked, onCheckedChange, disabled, title, }: {
        icon?: IconType;
        label: React.ReactNode;
        checked: boolean;
        onCheckedChange: (checked: boolean) => void;
        disabled?: boolean;
        title?: string;
    }) => React.JSX.Element;
    CheckItem: ({ icon, label, checked, onCheckedChange, count, extra, disabled, title, className, }: {
        icon?: IconType;
        label: React.ReactNode;
        checked: boolean;
        onCheckedChange: (checked: boolean) => void;
        count?: number;
        extra?: React.ReactNode;
        disabled?: boolean;
        title?: string;
        className?: string;
    }) => React.JSX.Element;
    ChoiceItem: ({ icon, label, value, selected, onSelect, closeOnSelect, disabled, title, }: {
        icon?: IconType;
        label: React.ReactNode;
        value?: React.ReactNode;
        selected: boolean;
        onSelect: () => void;
        closeOnSelect?: boolean;
        disabled?: boolean;
        title?: string;
    }) => React.JSX.Element;
    SubTrigger: ({ icon, label, value, accent, disabled, title, }: {
        icon?: IconType;
        label: React.ReactNode;
        value?: React.ReactNode;
        accent?: boolean;
        disabled?: boolean;
        title?: string;
    }) => React.JSX.Element;
    ChoiceSub: <T extends string>({ icon, label, options, value, onChange, defaultValue, disabled, title, }: {
        icon?: IconType;
        label: React.ReactNode;
        options: readonly MenuChoiceOption<T>[];
        value: T;
        onChange: (value: T) => void;
        /** 给了就在不等于它时把触发项标蓝。 */
        defaultValue?: T;
        disabled?: boolean;
        title?: string;
    }) => React.JSX.Element;
};
export {};
