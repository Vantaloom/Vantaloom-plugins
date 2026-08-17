// IM 接入示例 —— 会话投递（主干 H）这条链路唯一的人肉验收样本。
//
// 它演示的是**形状**，不是某个平台：真实的微信/Telegram 插件只需要把
// receiveInbound() 的调用方从「serve 路由」换成「平台的长轮询/回调」，
// 把 deliverOutbound() 里的日志换成平台的发消息 API，其余一行不用改。
//
// 完整链路：
//
//   外部消息（POST /inbound）
//     → vantaloom.sessions.send(target, msg)     ← 落盘、幂等、限流、授权都在宿主
//     → 宿主投进会话（在跑=入队 / 空闲=起一轮，绝不打断）
//     → agent 读到，本轮权限模式自动回落审批模式
//     → 那一轮结束 → vantaloom.sessions.observe 的处理函数拿到最终回复
//     → 插件「发回渠道」（本示例：写进 KV + 日志）
//
// 三件在真实 IM 接入里必须做对、而这里逐条演示的事：
//
//  1. **幂等键**：IM 平台重投是常态。不给 idempotencyKey，同一条消息就会变成
//     第二次 run（重复烧钱）。这里用平台的消息 id。
//  2. **bindingKey**：让同一个联系人始终落到同一个会话。映射由**宿主**维护
//     （工作台的「来源与投递」面板看得见、可一键关断），插件不必自建 KV 码本。
//  3. **回程按 deliveryId 配对**：observe 拿到的是「**我投的那条**触发的那一轮」
//     的最终回复，不是整个会话的订阅——所以 deliveryId → 发信人 的对应关系要
//     自己留一份（这里存在 KV 里，重启也在）。

const CHANNEL = "demo-im";
const CHANNEL_LABEL = "示例 IM";
const OUTBOX_KEY = "outbox";
const PENDING_KEY_PREFIX = "pending:";
const OUTBOX_MAX = 50;

// —— 小工具 ————————————————————————————————————————————————

function loadOutbox() {
  const stored = vantaloom.storage.get(OUTBOX_KEY);
  return Array.isArray(stored) ? stored : [];
}

function pushOutbox(item) {
  const list = loadOutbox();
  list.unshift(item);
  // 只留最近若干条：插件 KV 有 8MB 硬上限，一个只写不删的日志迟早把它撑满
  // （宿主的 image-vault 就是这么变成一个「只写不删」的坑的）。
  vantaloom.storage.set(OUTBOX_KEY, list.slice(0, OUTBOX_MAX));
}

// pending: deliveryId → 发信人。回程只带 deliveryId 与外部身份字段，但真实平台
// 往往还需要「回到哪个群 / 哪条消息下面」这类只有插件知道的上下文，所以这份表是
// 必要的。它存在 KV 里而不是内存 map —— 运行时重启后回程照样发得回去。
function rememberPending(deliveryId, info) {
  if (!deliveryId) return;
  vantaloom.storage.set(PENDING_KEY_PREFIX + deliveryId, info);
}

function takePending(deliveryId) {
  if (!deliveryId) return null;
  const key = PENDING_KEY_PREFIX + deliveryId;
  const info = vantaloom.storage.get(key);
  if (info) {
    vantaloom.storage.delete(key);
  }
  return info;
}

// —— 出站：把答复「发回渠道」————————————————————————————————
//
// 真实插件在这里调平台的发消息 API（vantaloom.fetch + network 权限）。
// 本示例只写日志 + KV，好让验收时能直接看到链路走通了。
function deliverOutbound(to, text, meta) {
  const entry = {
    at: new Date().toISOString(),
    to: to,
    text: text,
    meta: meta || {},
  };
  pushOutbox(entry);
  vantaloom.log("info", "[im-bridge] 发回 " + to + "：" + text);
  return entry;
}

// —— 入站：外部消息 → 会话 ——————————————————————————————————
//
// req = {userId, userName?, text, messageId?, project?, session?}
function receiveInbound(req) {
  const userId = String(req.userId || "").trim();
  const text = String(req.text || "").trim();
  if (!userId) {
    return { ok: false, error: "缺少 userId（渠道内的发信人 id）" };
  }
  if (!text) {
    return { ok: false, error: "缺少 text" };
  }

  // bindingKey 的约定：<渠道>:<渠道内 id>。宿主按它维护「这个联系人绑到了哪个
  // 会话」，首次接触时按 resolve 建立映射。
  const bindingKey = CHANNEL + ":" + userId;

  // 寻址：优先让宿主按绑定键找已绑的会话；没绑过就在授权工程里取**最近活跃**的
  // 那一个（工程为空时宿主会在只有一个授权工程的情况下替我们推断）。
  // 想每个联系人独占一个会话就把 resolve 换成 "new" —— 首次接触时新建，
  // 之后靠 bindingKey 自动回到同一个。
  const target = {
    bindingKey: bindingKey,
    resolve: "latest",
  };
  if (req.project) target.project = String(req.project);
  if (req.session) target.session = String(req.session);

  let result;
  try {
    result = vantaloom.sessions.send(target, {
      text: text,
      channel: CHANNEL,
      channelLabel: CHANNEL_LABEL,
      externalUser: userId,
      externalUserName: req.userName ? String(req.userName) : "",
      // 幂等键：平台的消息 id。**这是最容易漏、漏了最贵的一个字段**——
      // IM 平台重投一条消息，没有它就是第二次 run。
      idempotencyKey: req.messageId ? String(req.messageId) : "",
    });
  } catch (err) {
    // 宿主的拒绝一律可 catch：未授权、目标不在授权范围、超限流、队列满……
    // 把原因发回给发信人，比让他对着沉默的机器人干等强。
    const reason = String(err && err.message ? err.message : err);
    deliverOutbound(userId, "没能把你的消息送进去：" + reason, { failed: true });
    return { ok: false, error: reason };
  }

  if (result.deduped) {
    // 平台重投：宿主判重了，没有起第二轮。这是正常路径，不是错误。
    vantaloom.log("info", "[im-bridge] 重复消息已判重：" + req.messageId);
    return { ok: true, deduped: true };
  }

  rememberPending(result.deliveryId, {
    userId: userId,
    userName: req.userName || "",
    session: result.ref ? result.ref.session : "",
  });

  if (result.queued) {
    deliverOutbound(userId, "收到。这条对话正忙，你的消息已排进队列，处理完会回你。", {
      queued: true,
      session: result.ref ? result.ref.session : "",
    });
  }
  return {
    ok: true,
    queued: !!result.queued,
    deliveryId: result.deliveryId,
    session: result.ref ? result.ref.session : "",
  };
}

// —— 回程：agent 答完 → 发回渠道 ———————————————————————————
//
// **只会收到「自己投的那条消息触发的那一轮」的最终结果**（回程最小权限）：
// 没有会话历史、没有中间过程、没有别人投的消息。
vantaloom.sessions.observe(function (obs) {
  const pending = takePending(obs.deliveryId);
  const to = (pending && pending.userId) || obs.externalUser || "unknown";
  if (!obs.ok) {
    deliverOutbound(to, "这一轮没能正常结束：" + (obs.error || "未知错误"), { failed: true });
    return;
  }
  let text = obs.reply || "（agent 这一轮没有给出文字回复）";
  if (obs.truncated) {
    // 宿主明说截断过。**必须转告**——否则发信人会把半截答复当完整的。
    text += "\n（回复过长，已截断）";
  }
  deliverOutbound(to, text, { session: obs.ref && obs.ref.session, runId: obs.runId });
});

// —— serve 路由：本示例的「外部平台」——————————————————————————
//
// 真实插件不需要这两条：微信/TG 用的是**出站长轮询**，根本不需要入站面。
// 这里用 serve 只是为了让验收能用一条 curl 打进来。

vantaloom.route("POST /inbound", function (req) {
  const payload = req.json || {};
  const out = receiveInbound(payload);
  return { status: out.ok ? 200 : 400, json: out };
});

vantaloom.route("GET /outbox", function () {
  return { status: 200, json: { outbox: loadOutbox() } };
});

// —— agent 工具：让用户在对话里直接看这座桥发回去了什么 ————————————
vantaloom.tool("im_bridge_outbox", function () {
  const list = loadOutbox();
  if (list.length === 0) {
    return "这座 IM 桥还没有发回过任何消息。";
  }
  const lines = list.slice(0, 20).map(function (item) {
    return "- [" + item.at + "] → " + item.to + "：" + item.text;
  });
  return "最近发回渠道的消息（共 " + list.length + " 条，显示前 20 条）：\n" + lines.join("\n");
});
