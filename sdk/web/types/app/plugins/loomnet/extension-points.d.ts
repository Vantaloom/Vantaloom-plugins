import type * as React from "react";
export declare const LOOMNET_TRANSPORT_PANELS = "loomnet.transport-panels";
export interface LoomnetTransportPanelProps {
    targetNodeId: string;
    onFleetChanged: () => void;
}
export interface LoomnetTransportPanelEntry {
    id: string;
    order?: number;
    label: string;
    icon?: React.ComponentType<{
        className?: string;
    }>;
    render: (props: LoomnetTransportPanelProps) => React.ReactNode;
}
export { SettingsCard } from "./settings-card";
