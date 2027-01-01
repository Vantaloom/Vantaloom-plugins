import "../../../../../ambient"
import type { ComposerOptions } from "./api";
/** The old mount effect could write auto without a menu pick. Keep other saved choices. */
export declare function restoredPermissionMode(options: ComposerOptions | undefined, applied?: string): string;
