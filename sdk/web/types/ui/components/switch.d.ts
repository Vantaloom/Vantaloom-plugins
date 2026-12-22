import * as React from "react";
type SwitchProps = Omit<React.ComponentProps<"button">, "defaultChecked"> & {
    checked?: boolean;
    defaultChecked?: boolean;
    onCheckedChange?: (checked: boolean) => void;
};
declare function Switch({ className, checked, defaultChecked, onCheckedChange, disabled, onClick, ...props }: SwitchProps): React.JSX.Element;
export { Switch };
