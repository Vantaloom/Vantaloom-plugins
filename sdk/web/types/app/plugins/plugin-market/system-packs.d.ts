import { type LucideIcon } from "lucide-react";
export declare const SYSTEM_PACK_PREFIX = "system.pack.";
/** 系统包的短名（id 去掉前缀），按排列顺序。 */
export declare const SYSTEM_PACK_NAMES: readonly string[];
export declare function isSystemPackId(id: string): boolean;
export interface SystemPackDisplay {
    name: string;
    summary: string;
    icon: LucideIcon | undefined;
    hue: number | undefined;
    /** 排序用：上表里的位置，不认识的排最后。 */
    order: number;
}
/** 一个系统包的名字、一句话、图标与底色；词典里没有的用后端给的名字（不编一个）。 */
export declare function systemPackDisplay(id: string, fallbackName: string): SystemPackDisplay;
