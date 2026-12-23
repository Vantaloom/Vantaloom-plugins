import "../../../../../ambient"
import "@vantaloom/plugin-sdk/plugins/drag-drop/extension-points"
import type { WorkbenchDropHit } from "@vantaloom/plugin-sdk/plugins/drag-drop/extension-points";
export declare const COMPOSER_DROP_ATTR = "data-vtl-drop-composer";
export declare const COMPOSER_DROP_TARGET_ID = "composer";
export interface ComposerDropData {
    composerId: string;
}
export declare function isComposerDropHit(hit: WorkbenchDropHit, composerId: string): boolean;
declare module "@vantaloom/plugin-sdk/plugins/drag-drop/extension-points" {
    interface WorkbenchDragPayload {
        /** 若提供，拖入输入框时插入此 token。 */
        composerToken?: string;
    }
}
