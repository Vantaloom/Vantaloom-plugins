import * as React from "react";
import { type TopAnchor } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/earlier-prefetch";
import type { AgentConversationFlowEvent } from "@vantaloom/plugin-sdk/plugins/conversation-flow/agent-conversation-flow/types";
export type FlowVirtualRow = {
    event: AgentConversationFlowEvent;
    rowKey: string;
    index: number;
    offset: number;
    height: number;
    autoOpen: boolean;
    showActions: boolean;
};
export type FlowScrollMemory = {
    top: number;
    atBottom: boolean;
    anchor?: TopAnchor & {
        eventIds: string[];
    };
    heights?: Record<string, number>;
};
export declare const SCROLL_MEMORY: Map<string, FlowScrollMemory>;
export declare const SCROLL_MEMORY_LIMIT = 64;
export declare const MAX_PARKED_ROW_HEIGHTS = 20000;
export declare function readMotionDurationMs(name: string, fallback: number): number;
export declare function readMotionEase(name: string): (x: number) => number;
export declare function prefersReducedMotion(): boolean;
export declare function rawEventIdsOf(event: AgentConversationFlowEvent): string[];
export declare function anchorRowKeyForRowId(rows: ReadonlyArray<{
    rowKey: string;
    event: AgentConversationFlowEvent;
}>, rowId: string): string | undefined;
export declare function useTailOverscroll(tailOverscroll: number | undefined, viewportRef: React.RefObject<HTMLDivElement | null>, writeScrollTop: (viewport: HTMLElement, top: number) => void): {
    shownOverscroll: number;
    overscrollRef: React.RefObject<number>;
};
export declare function useFlowScrollMemory({ scrollRestoreKey, viewportRef, virtualRowsRef, measuredHeightsRef, shouldFollowBottomRef, lastAtBottomRef, measureContentTop, bumpHeights, }: {
    scrollRestoreKey?: string;
    viewportRef: React.RefObject<HTMLDivElement | null>;
    virtualRowsRef: React.RefObject<FlowVirtualRow[]>;
    measuredHeightsRef: React.RefObject<Map<string, number> | null>;
    shouldFollowBottomRef: React.MutableRefObject<boolean>;
    lastAtBottomRef: React.MutableRefObject<boolean | null>;
    measureContentTop: () => number;
    bumpHeights: () => void;
}): {
    scrollWindowKey: string | null | undefined;
    pendingRestoreRef: React.RefObject<number | null>;
    pendingAnchorRestoreRef: React.RefObject<TopAnchor | null>;
    rememberScroll: (full?: boolean) => void;
};
