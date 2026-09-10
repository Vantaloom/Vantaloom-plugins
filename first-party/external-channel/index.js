// 外部信道插件（external-channel，docs/external-channel-plugin.md §5）。
// 外部 agent 面契约：
//   POST /v1/plugin-serve/external-channel/send
//     {sessionId, content, title?, wait?, timeoutSec?}
//     → {ok, sessionId, conversationId, eventId}
//     → wait:true 时挂起，用户回复后返回 {messages:[{eventId,text,images[]}], timedOut}
//   POST /v1/plugin-serve/external-channel/wait
//     {sessionId, sinceEventId?, timeoutSec?}
//     → {messages, timedOut}（游标缺省 = 本信道最近一次投递的 AI 消息）
// goja 语法面：无可选链 / 无空值合并 / 无定时器；长等待一律经 park 指令交 host。

const SESSION_KEY_PREFIX = "session:"
const SESSION_ID_RE = /^[A-Za-z0-9._-]{8,64}$/

function bad(status, message) {
  return { status: status, json: { error: message } }
}

function normalizeSessionId(raw) {
  const sessionId = typeof raw === "string" ? raw.trim() : ""
  if (!SESSION_ID_RE.test(sessionId)) {
    return null
  }
  return sessionId
}

function loadSession(sessionId) {
  const stored = vantaloom.storage.get(SESSION_KEY_PREFIX + sessionId)
  if (stored && typeof stored === "object" && typeof stored.conversationId === "string") {
    return stored
  }
  return null
}

function saveSession(sessionId, session) {
  vantaloom.storage.set(SESSION_KEY_PREFIX + sessionId, session)
}

function clampTimeout(raw) {
  let sec = typeof raw === "number" ? Math.floor(raw) : 0
  if (!sec || sec < 1) {
    sec = 300
  }
  if (sec > 570) {
    sec = 570
  }
  return sec
}

// 确保 sessionId 对应的会话存在（storage 映射 → 存在性探测 → 缺失即重建）。
function ensureConversation(sessionId, title) {
  const existing = loadSession(sessionId)
  if (existing) {
    const probe = vantaloom.api(
      "/v1/agent/external-channel/" + encodeURIComponent(existing.conversationId)
    )
    if (probe.ok) {
      return existing
    }
    // 会话被删/回收——丢弃陈旧映射，走重建。
  }
  const created = vantaloom.api("/v1/agent/external-channel/conversations", {
    method: "POST",
    body: { title: title && typeof title === "string" ? title : sessionId },
  })
  if (!created.ok || !created.json || typeof created.json.conversationId !== "string") {
    throw new Error("创建外部信道会话失败: HTTP " + created.status + " " + created.text)
  }
  const session = { conversationId: created.json.conversationId, lastAssistantEventId: "" }
  saveSession(sessionId, session)
  return session
}

vantaloom.route("POST /send", function (req) {
  const body = req.json
  if (!body || typeof body !== "object") {
    return bad(400, "请求体必须是 JSON 对象：{sessionId, content, title?, wait?, timeoutSec?}")
  }
  const sessionId = normalizeSessionId(body.sessionId)
  if (!sessionId) {
    return bad(400, "sessionId 非法：需要 8-64 位的 [A-Za-z0-9._-]（建议足够随机，如 cc-a8f3k2x9q1）")
  }
  const content = typeof body.content === "string" ? body.content : ""
  if (!content.trim()) {
    return bad(400, "content 不能为空（支持 markdown）")
  }
  const session = ensureConversation(sessionId, body.title)
  let posted = vantaloom.api(
    "/v1/agent/external-channel/" + encodeURIComponent(session.conversationId) + "/message",
    { method: "POST", body: { content: content } }
  )
  if (posted.status === 404) {
    // 映射指向的会话已消失（探测与写入之间被删）：重建一次再投。
    vantaloom.storage.delete(SESSION_KEY_PREFIX + sessionId)
    const rebuilt = ensureConversation(sessionId, body.title)
    session.conversationId = rebuilt.conversationId
    posted = vantaloom.api(
      "/v1/agent/external-channel/" + encodeURIComponent(session.conversationId) + "/message",
      { method: "POST", body: { content: content } }
    )
  }
  if (!posted.ok || !posted.json || typeof posted.json.eventId !== "string") {
    return bad(502, "投递消息失败: HTTP " + posted.status + " " + posted.text)
  }
  session.lastAssistantEventId = posted.json.eventId
  saveSession(sessionId, session)
  if (body.wait === true) {
    return {
      park: {
        conversationId: session.conversationId,
        afterEventId: posted.json.eventId,
        timeoutSec: clampTimeout(body.timeoutSec),
      },
    }
  }
  return {
    json: {
      ok: true,
      sessionId: sessionId,
      conversationId: session.conversationId,
      eventId: posted.json.eventId,
    },
  }
})

vantaloom.route("POST /wait", function (req) {
  const body = req.json
  if (!body || typeof body !== "object") {
    return bad(400, "请求体必须是 JSON 对象：{sessionId, sinceEventId?, timeoutSec?}")
  }
  const sessionId = normalizeSessionId(body.sessionId)
  if (!sessionId) {
    return bad(400, "sessionId 非法：需要 8-64 位的 [A-Za-z0-9._-]")
  }
  const session = loadSession(sessionId)
  if (!session) {
    return bad(404, "未知 sessionId：请先 POST /send 建立会话")
  }
  let after = typeof body.sinceEventId === "string" ? body.sinceEventId.trim() : ""
  if (!after) {
    after = session.lastAssistantEventId || ""
  }
  return {
    park: {
      conversationId: session.conversationId,
      afterEventId: after,
      timeoutSec: clampTimeout(body.timeoutSec),
    },
  }
})
