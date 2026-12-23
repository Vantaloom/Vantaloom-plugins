import type { Context, Events } from "cordis";
export declare function tell<A extends unknown[]>(listener: (...args: A) => void, what: string, ...args: A): void;
/** Subscribers may come and go while this runs. */
export declare function tellAll<A extends unknown[]>(listeners: ReadonlySet<(...args: A) => void>, what: string, ...args: A): void;
/** Tells every plugin about an event at once. `ctx.emit` stops at the first listener that throws. */
export declare function announce<K extends keyof Events>(ctx: Context, event: K, ...args: Parameters<Events[K]>): void;
/** The answer of a plugin, or `otherwise` when it fails to give one. */
export declare function ask<T>(question: () => T, what: string, otherwise: T): T;
