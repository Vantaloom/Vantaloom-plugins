import { type CompanionItemOption } from "@vantaloom/workbench-kernel";
export interface CompanionRailButtonProps {
    item: CompanionItemOption;
    active: boolean;
    onSelect: () => void;
}
export declare function DefaultCompanionRailButton({ item, active, onSelect }: CompanionRailButtonProps): import("react").JSX.Element;
export declare function CompanionRail(): import("react").JSX.Element | null;
