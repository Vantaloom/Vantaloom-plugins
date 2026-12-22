export interface TransportClock {
    wallNow(): number;
    monoNow(): number;
    setTimeout(fn: () => void, ms: number): ReturnType<typeof globalThis.setTimeout>;
    clearTimeout(id: ReturnType<typeof globalThis.setTimeout>): void;
    random(): number;
}
export declare const DEFAULT_CLOCK: TransportClock;
/**
 * Monotonic connection activity tracker, OS sleep/hibernation wall-vs-monotonic
 * clock-jump detector, and watchdog / retry timer coordinator.
 */
export declare class WatchdogClock {
    readonly clock: TransportClock;
    readonly watchdogIdleMs: number;
    readonly sleepJumpThresholdMs: number;
    private lastActivityMonoMs;
    private lastClockSampleWallMs;
    private lastClockSampleMonoMs;
    private retryTimer;
    private watchdogTimer;
    constructor(options: {
        clock?: TransportClock;
        watchdogIdleMs: number;
        sleepJumpThresholdMs: number;
    });
    touchActivity(): void;
    idleDurationMs(): number;
    /**
     * Detects OS sleep/hibernation where wall-clock jumps forward far more than monotonic time.
     */
    checkSleepClockJump(): boolean;
    scheduleRetry(delayMs: number, fn: () => void): void;
    clearRetryTimer(): void;
    armWatchdog(onTick: () => void): void;
    clearWatchdog(): void;
}
