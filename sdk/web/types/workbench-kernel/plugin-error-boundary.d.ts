import * as React from "react";
import type { Context } from "cordis";
export interface SlotItemErrorBoundaryProps {
    ctx: Context;
    slotId: string;
    itemId: string;
    owner: string;
    children: React.ReactNode | (() => React.ReactNode);
}
interface BoundaryState {
    failed: boolean;
    errorMessage: string;
}
export declare class SlotItemErrorBoundary extends React.Component<SlotItemErrorBoundaryProps, BoundaryState> {
    state: BoundaryState;
    static getDerivedStateFromError(err: unknown): BoundaryState;
    componentDidCatch(error: unknown): void;
    render(): React.ReactNode;
}
export interface PluginViewFallbackProps {
    errorMessage: string;
    reset: () => void;
}
export interface PluginViewErrorBoundaryProps {
    ctx?: Context | null;
    pluginId: string;
    surface: string;
    resetKey?: string;
    renderFallback: (props: PluginViewFallbackProps) => React.ReactNode;
    children: React.ReactNode | (() => React.ReactNode);
}
export declare class PluginViewErrorBoundary extends React.Component<PluginViewErrorBoundaryProps, BoundaryState> {
    state: BoundaryState;
    static getDerivedStateFromError(err: unknown): BoundaryState;
    componentDidUpdate(prevProps: PluginViewErrorBoundaryProps): void;
    componentDidCatch(error: unknown): void;
    private handleReset;
    render(): React.ReactNode;
}
export {};
