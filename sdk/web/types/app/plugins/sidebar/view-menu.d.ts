import * as React from "react";
import { activeFilterCount, type ChoiceOption, type FilterCategory, type FilterOption, type IconType, isDefaultView, sanitizeView, useSavedView, type ViewConfig, type ViewState, type VisibilityItem } from "./view-storage";
export { activeFilterCount, type ChoiceOption, type FilterCategory, type FilterOption, type IconType, isDefaultView, sanitizeView, useSavedView, type ViewConfig, type ViewState, type VisibilityItem, };
export declare function ViewMenu({ config, view, onChange, childrenLabel, childrenIcon: ChildrenIcon, actionsSlot, children, }: {
    config: ViewConfig;
    view: ViewState;
    onChange: (next: ViewState) => void;
    childrenLabel?: string | null;
    childrenIcon?: IconType;
    actionsSlot?: string;
    children?: React.ReactNode;
}): React.JSX.Element;
