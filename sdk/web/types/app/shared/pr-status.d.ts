import { type LucideIcon } from "lucide-react";
export type PrStatus = "open" | "draft" | "merged" | "closed";
export declare const PR_STATUS_META: Record<PrStatus | "none", {
    label: string;
    Icon: LucideIcon;
    className: string;
}>;
export declare function PrStatusIcon({ status, className, }: {
    status: PrStatus | "none";
    className?: string;
}): import("react").JSX.Element;
