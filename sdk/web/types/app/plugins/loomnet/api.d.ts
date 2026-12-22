import { type LoomCandidateRoute, type LoomNetSnapshot, type LoomTrafficStats, LoomTransportKind } from "@vantaloom/contracts";
export { MachineTabs, machineIcon } from "./machine-tabs";
export declare const LOOMNET_SERVICE = "loomnet";
export declare const LOOMNET_SETTINGS_PAGE = "loomnet";
export declare const LOOMNET_OVERLAY_PAGE = "loomnet-overlay";
export type LoomTransport = "local" | "lan" | "p2p" | "public" | "direct" | "mesh" | "relay" | "offline";
export interface LoomMachine {
    id: string;
    canonicalId?: string;
    name: string;
    role: string;
    os: string;
    isSelf: boolean;
    online: boolean;
    isolated?: boolean;
    transport: LoomTransport;
    statusText: string;
    latencyMs?: number;
    spkiFingerprint?: string;
    endpoints?: readonly string[];
    routePreference?: string;
    activeRouteId?: string;
    hopCount?: number;
    activePathNames?: readonly string[];
    candidateRoutes?: readonly LoomCandidateRoute[];
    natSummary?: string;
    traffic?: LoomTrafficStats;
}
export interface LoomHubLink {
    loggedIn: boolean;
    connected: boolean;
    overlay: boolean;
    lastCheckedAt: string;
    lastError?: string;
}
export interface LoomnetService {
    subscribe(listener: () => void): () => void;
    machines(): readonly LoomMachine[];
    machine(id: string): LoomMachine | undefined;
    hub(): LoomHubLink;
    fleetTraffic(): LoomTrafficStats | null;
    live(): boolean;
    snapshot(nodeId?: string): LoomNetSnapshot | null;
    refresh(nodeId?: string): Promise<void>;
    updateSelfProfile(name: string, role?: string, nodeId?: string): Promise<void>;
    generatePairingTicket(advertiseAddr?: string, nodeId?: string): Promise<string>;
    connectPeerTicket(ticket: string, customName?: string, nodeId?: string): Promise<void>;
    setRoutePreference(machineId: string, preference: string, nodeId?: string): Promise<void>;
    probeRoutes(machineId?: string, nodeId?: string): Promise<void>;
    setIsolation(machineId: string, isolated: boolean, nodeId?: string): Promise<void>;
    removePeer(machineId: string, nodeId?: string): Promise<void>;
    requestDirectionalAccess(params: {
        targetNodeId?: string;
        targetName?: string;
        targetSpki?: string;
        targetEndpoint: string;
        viaHopNodeId?: string;
    }, nodeId?: string): Promise<void>;
    decideInboundAccess(params: {
        requestId: string;
        fromNodeId: string;
        allow: boolean;
        allowTransit: boolean;
    }, nodeId?: string): Promise<void>;
    revokeDirectionalAccess(peerNodeId: string, direction: "outbound" | "inbound" | "transit" | "all", transitId?: string, nodeId?: string): Promise<void>;
}
declare module "cordis" {
    interface Context {
        loomnet: LoomnetService;
    }
}
export declare const SELF_ONLY: readonly LoomMachine[];
export declare function useLoomnet(): LoomnetService | undefined;
export declare function useLoomnetValue<T>(select: (service: LoomnetService) => T, fallback: T): T;
export declare function useMachines(): readonly LoomMachine[];
export declare function machineNameOf(machines: readonly LoomMachine[], id: string): string;
export declare function mapProtoTransport(k: LoomTransportKind): LoomTransport;
export declare function machineDotClass(machine: Pick<LoomMachine, "online" | "transport">): string;
