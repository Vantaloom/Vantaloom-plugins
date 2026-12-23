const DEFAULT_CLOCK = {
  wallNow: () => Date.now(),
  monoNow: () => typeof performance !== "undefined" ? performance.now() : Date.now(),
  setTimeout: (fn, ms) => globalThis.setTimeout(fn, ms),
  clearTimeout: (id) => globalThis.clearTimeout(id),
  random: () => Math.random()
};
class WatchdogClock {
  clock;
  watchdogIdleMs;
  sleepJumpThresholdMs;
  lastActivityMonoMs;
  lastClockSampleWallMs;
  lastClockSampleMonoMs;
  retryTimer = null;
  watchdogTimer = null;
  constructor(options) {
    this.clock = options.clock ?? DEFAULT_CLOCK;
    this.watchdogIdleMs = options.watchdogIdleMs;
    this.sleepJumpThresholdMs = options.sleepJumpThresholdMs;
    this.lastClockSampleWallMs = this.clock.wallNow();
    this.lastClockSampleMonoMs = this.clock.monoNow();
    this.lastActivityMonoMs = this.lastClockSampleMonoMs;
  }
  touchActivity() {
    this.lastActivityMonoMs = this.clock.monoNow();
    this.lastClockSampleMonoMs = this.lastActivityMonoMs;
    this.lastClockSampleWallMs = this.clock.wallNow();
  }
  idleDurationMs() {
    return this.clock.monoNow() - this.lastActivityMonoMs;
  }
  /**
   * Detects OS sleep/hibernation where wall-clock jumps forward far more than monotonic time.
   */
  checkSleepClockJump() {
    const wall = this.clock.wallNow();
    const mono = this.clock.monoNow();
    const wallDelta = wall - this.lastClockSampleWallMs;
    const monoDelta = mono - this.lastClockSampleMonoMs;
    this.lastClockSampleWallMs = wall;
    this.lastClockSampleMonoMs = mono;
    return wallDelta - monoDelta > this.sleepJumpThresholdMs;
  }
  scheduleRetry(delayMs, fn) {
    this.clearRetryTimer();
    this.retryTimer = this.clock.setTimeout(() => {
      this.retryTimer = null;
      fn();
    }, delayMs);
  }
  clearRetryTimer() {
    if (this.retryTimer !== null) {
      this.clock.clearTimeout(this.retryTimer);
      this.retryTimer = null;
    }
  }
  armWatchdog(onTick) {
    this.clearWatchdog();
    const checkEvery = Math.max(250, Math.floor(this.watchdogIdleMs / 2));
    this.watchdogTimer = this.clock.setTimeout(() => {
      this.watchdogTimer = null;
      onTick();
    }, checkEvery);
  }
  clearWatchdog() {
    if (this.watchdogTimer !== null) {
      this.clock.clearTimeout(this.watchdogTimer);
      this.watchdogTimer = null;
    }
  }
}
export {
  DEFAULT_CLOCK,
  WatchdogClock
};
