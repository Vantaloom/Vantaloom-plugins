import { Code } from "@connectrpc/connect";
import { RawQosPriority } from "@vantaloom/contracts";
export declare const MUX_MAGIC = 86;
export declare const MUX_HEADER_LEN = 12;
export declare const MUX_KIND: {
    readonly RPC_OPEN: 1;
    readonly RPC_MESSAGE: 3;
    readonly RPC_END: 4;
    readonly RPC_CANCEL: 5;
    readonly RAW_FRAME: 16;
    readonly PING: 32;
    readonly PONG: 33;
};
export declare const MUX_FLAG: {
    readonly UNARY: number;
    readonly ERROR: number;
};
export declare function mapConnectCodeString(raw: string | undefined): Code;
export declare function qosNumberToPriority(qosProtoEnum: number | undefined): RawQosPriority;
export declare function extractRoutingHeaders(headerInit: HeadersInit | undefined, msg: unknown): {
    headers: Record<string, string>;
    priority: RawQosPriority;
};
export declare function encodeMuxFrame(kind: number, priority: RawQosPriority, flags: number, streamId: number, seq: number, payload?: Uint8Array): Uint8Array;
export declare function encodeMuxOpenPayload(rpcPath: string, headers: Record<string, string>, protoBytes: Uint8Array): Uint8Array;
export declare function decodeMuxErrorPayload(payload: Uint8Array): {
    code: Code;
    message: string;
};
