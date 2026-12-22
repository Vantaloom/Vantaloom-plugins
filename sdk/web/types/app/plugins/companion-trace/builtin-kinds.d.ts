import { type TraceDetailProps, type TraceKindEntry } from "./extension-points";
declare function GenericDetail({ event }: TraceDetailProps): import("react").JSX.Element;
export declare const BUILTIN_TRACE_KINDS: TraceKindEntry[];
export { GenericDetail as TraceGenericDetail };
