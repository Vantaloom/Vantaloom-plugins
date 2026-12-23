const INPUT_REQUEST_LISTS = {
  /** 待用户回应的请求从哪来。entry: InputRequestSource */
  sources: "input-requests.sources",
  /**
   * 跨会话「现在在等用户的事件」从哪来（主会话的卡里排子代理的请求、收件箱都靠它，不去翻每个会话的事件）。
   * entry: PendingEventFeed。本插件自带一条：acp-host 与 harness 的主题（远端机器按需拉 RPC）。
   */
  feeds: "input-requests.feeds"
};
export {
  INPUT_REQUEST_LISTS
};
