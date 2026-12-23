import { PriorityFrameQueue, QosTier, RawQosPriority } from "@vantaloom/contracts";
function qosTierToRawPriority(tier) {
  switch (tier) {
    case QosTier.P0_INTERACTIVE:
      return RawQosPriority.P0_INTERACTIVE;
    case QosTier.P1_CONTROL:
      return RawQosPriority.P1_CONTROL;
    case QosTier.P2_THROUGHPUT:
      return RawQosPriority.P2_THROUGHPUT;
    case QosTier.P3_BULK:
      return RawQosPriority.P3_BULK;
    default:
      return RawQosPriority.P1_CONTROL;
  }
}
function createCommandId() {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  return `cmd-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`;
}
class QosRpcScheduler {
  maxConcurrentLowerTierRpcs;
  activeLowerTierRpcs = 0;
  rpcQueue = new PriorityFrameQueue(2048);
  constructor(maxConcurrentLowerTierRpcs) {
    this.maxConcurrentLowerTierRpcs = maxConcurrentLowerTierRpcs;
  }
  schedule(qos, task, signal) {
    if (signal?.aborted) {
      return Promise.reject(signal.reason ?? new DOMException("Aborted", "AbortError"));
    }
    if (qos === QosTier.P0_INTERACTIVE || this.activeLowerTierRpcs < this.maxConcurrentLowerTierRpcs) {
      return this.executeTask(qos, task, signal);
    }
    const rawPri = qosTierToRawPriority(qos);
    return new Promise((resolve, reject) => {
      let settled = false;
      const onAbort = () => {
        if (settled) return;
        settled = true;
        reject(signal?.reason ?? new DOMException("Aborted", "AbortError"));
      };
      signal?.addEventListener("abort", onAbort, { once: true });
      const ok = this.rpcQueue.enqueue(rawPri, {
        run: () => {
          signal?.removeEventListener("abort", onAbort);
          if (settled || signal?.aborted) {
            this.pump();
            return;
          }
          settled = true;
          this.executeTask(qos, task, signal).then(resolve, reject);
        }
      });
      if (!ok) {
        signal?.removeEventListener("abort", onAbort);
        settled = true;
        reject(new Error("RPC QoS queue backpressure limit exceeded"));
      }
    });
  }
  clear() {
    this.rpcQueue.clear();
  }
  executeTask(qos, task, signal) {
    const isLower = qos !== QosTier.P0_INTERACTIVE;
    if (isLower) this.activeLowerTierRpcs++;
    const ctrl = new AbortController();
    const onExternalAbort = () => ctrl.abort(signal?.reason);
    signal?.addEventListener("abort", onExternalAbort, { once: true });
    return (async () => task(ctrl.signal))().finally(() => {
      signal?.removeEventListener("abort", onExternalAbort);
      if (isLower) {
        this.activeLowerTierRpcs = Math.max(0, this.activeLowerTierRpcs - 1);
        this.pump();
      }
    });
  }
  pump() {
    while (this.activeLowerTierRpcs < this.maxConcurrentLowerTierRpcs && this.rpcQueue.size > 0) {
      const next = this.rpcQueue.dequeue();
      if (!next) break;
      next.run();
    }
  }
}
export {
  QosRpcScheduler,
  createCommandId,
  qosTierToRawPriority
};
