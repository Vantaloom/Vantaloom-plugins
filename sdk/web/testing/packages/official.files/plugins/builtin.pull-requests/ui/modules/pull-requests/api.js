import * as React from "react";
import { useManagedPlugins, useWorkbench } from "@vantaloom/workbench-kernel";
import { getLocale, t } from "@vantaloom/plugin-sdk/shared/i18n";
import { MESSAGES, NS } from "../../data/i18n";
const PULL_REQUESTS_SERVICE = "pullRequests";
function resolvePrText(key) {
  const translated = t(NS, key);
  if (translated !== key) return translated;
  return getLocale() === "en" ? MESSAGES.en[key] : MESSAGES.zh[key];
}
const PR_STATUS_LABEL = {
  get open() {
    return resolvePrText("status.open");
  },
  get draft() {
    return resolvePrText("status.draft");
  },
  get merged() {
    return resolvePrText("status.merged");
  },
  get closed() {
    return resolvePrText("status.closed");
  }
};
const REVIEW_STATE_LABEL = {
  get waiting() {
    return resolvePrText("review.pending");
  },
  get reviewing() {
    return resolvePrText("review.reviewing");
  },
  get done() {
    return resolvePrText("review.done");
  }
};
function reviewRoute(pr) {
  return `/reviews/${pr.number}${pr.review ? `/c/${encodeURIComponent(pr.review.conversationId)}` : ""}`;
}
const MERGE_METHOD_LABEL = {
  get squash() {
    return resolvePrText("merge.squash");
  },
  get merge() {
    return resolvePrText("merge.merge");
  },
  get rebase() {
    return resolvePrText("merge.rebase");
  }
};
function usePullRequests() {
  const ctx = useWorkbench();
  const plugins = useManagedPlugins();
  return React.useMemo(() => ctx.pullRequests, [ctx, plugins]);
}
function usePullRequestsValue(select) {
  const service = usePullRequests();
  const subscribe = React.useCallback((listener) => service.subscribe(listener), [service]);
  const get = React.useCallback(() => select(service), [select, service]);
  return React.useSyncExternalStore(subscribe, get, get);
}
function usePullRequest(number) {
  return usePullRequestsValue(
    React.useCallback(
      (service) => number === void 0 ? void 0 : service.get(number),
      [number]
    )
  );
}
export {
  MERGE_METHOD_LABEL,
  PR_STATUS_LABEL,
  PULL_REQUESTS_SERVICE,
  REVIEW_STATE_LABEL,
  reviewRoute,
  usePullRequest,
  usePullRequests,
  usePullRequestsValue
};
