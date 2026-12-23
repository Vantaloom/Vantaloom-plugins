import { type TraceDetailProps, type TraceKindEntry } from "./modules/companion-trace/extension-points";
declare function GenericDetail({ event }: TraceDetailProps): import("react/jsx-runtime").JSX.Element;
export declare const BUILTIN_TRACE_KINDS: TraceKindEntry[];
export { GenericDetail as TraceGenericDetail };
