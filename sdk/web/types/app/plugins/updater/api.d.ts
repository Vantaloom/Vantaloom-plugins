import { type SelfUpdateState } from "@vantaloom/workbench-kernel";
export declare const UPDATE_PAGE = "updates";
export declare const EMPTY_UPDATE: SelfUpdateState;
export declare function updateBusy(state: SelfUpdateState): boolean | undefined;
export declare function marketWritesBlocked(state: SelfUpdateState): boolean;
export declare function useMarketWritesBlocked(): boolean;
export declare function updateFailed(state: SelfUpdateState): boolean;
