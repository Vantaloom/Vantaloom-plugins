#!/usr/bin/env node
// sidecar-http 示例进程。
//
// 与 stdio 变体的区别只有**传输**：这里子进程自己在回环上起一个 HTTP 服务，
// 把实际端口写进宿主指定的端口文件，宿主据此发现它。
//
//   宿主 → 子进程环境变量：
//     VANTALOOM_SIDECAR_PORT_FILE  把监听端口写到这里（宿主轮询它来发现服务）
//     VANTALOOM_SIDECAR_TOKEN      每个请求必须带 Authorization: Bearer <token>
//     VANTALOOM_SIDECAR_PLUGIN_ID  插件 id
//
//   端点：
//     GET  /info    → {"tools":[…]}   ← 同时是健康探测端点
//     POST /invoke  → {"content":"…"} ← 入参 {"tool":"…","args":{…},…}
//
// **必须绑 127.0.0.1，并且必须校验 token。** 回环端口对本机任何进程（以及任何网页）
// 都是可达的——一个不校验来源的本机 HTTP 服务等于把插件能力开放给了整台机器。
//
// 这里 stdout 与 stderr 都不承载协议，所以两条都是日志线，会原样落进工作台的日志面板。

import http from "node:http"
import fs from "node:fs"
import process from "node:process"

const PORT_FILE = process.env.VANTALOOM_SIDECAR_PORT_FILE ?? ""
const TOKEN = process.env.VANTALOOM_SIDECAR_TOKEN ?? ""
const PLUGIN_ID = process.env.VANTALOOM_SIDECAR_PLUGIN_ID ?? "(unknown)"

const started = Date.now()
let calls = 0

function authorized(request) {
  if (!TOKEN) {
    // 宿主没给 token 就说明接线错了。**不要在这种情况下放行**——
    // 「配置缺失时降级为不鉴权」是这类服务最经典的洞。
    return false
  }
  const header = request.headers.authorization ?? ""
  return header === `Bearer ${TOKEN}`
}

function json(response, status, body) {
  const text = JSON.stringify(body)
  response.writeHead(status, { "content-type": "application/json; charset=utf-8" })
  response.end(text)
}

function invoke(tool, args) {
  calls += 1
  switch (tool) {
    case "clock_now": {
      const zone = typeof args?.zone === "string" && args.zone ? args.zone : undefined
      const now = new Date()
      const formatted = zone
        ? now.toLocaleString("zh-CN", { timeZone: zone })
        : now.toLocaleString("zh-CN")
      return { content: `[pid ${process.pid}] ${formatted}${zone ? `（${zone}）` : ""}` }
    }
    case "clock_stats": {
      const uptime = Math.round((Date.now() - started) / 1000)
      return {
        content:
          `pid=${process.pid} 端口=${server.address()?.port} 已存活 ${uptime}s，` +
          `处理过 ${calls} 次调用。插件 id=${PLUGIN_ID}`,
      }
    }
    case "clock_crash": {
      console.warn("收到 clock_crash：这个进程要故意退出了（退出码 9）")
      setTimeout(() => process.exit(9), 50)
      return { content: "这个 sidecar 进程会在 50ms 后以退出码 9 崩掉。宿主应当退避后重启它。" }
    }
    default:
      throw new Error(`未知工具：${tool}`)
  }
}

const server = http.createServer((request, response) => {
  if (!authorized(request)) {
    json(response, 401, { error: "缺少或错误的 sidecar token" })
    return
  }
  if (request.method === "GET" && request.url === "/info") {
    json(response, 200, { tools: ["clock_now", "clock_stats", "clock_crash"] })
    return
  }
  if (request.method === "POST" && request.url === "/invoke") {
    let body = ""
    request.setEncoding("utf8")
    request.on("data", (chunk) => {
      body += chunk
      if (body.length > 1_000_000) {
        request.destroy()
      }
    })
    request.on("end", () => {
      try {
        const payload = JSON.parse(body || "{}")
        json(response, 200, invoke(payload.tool, payload.args))
      } catch (error) {
        json(response, 400, { error: String(error?.message ?? error) })
      }
    })
    return
  }
  json(response, 404, { error: "未知端点" })
})

// 端口交给内核分配（0），再把真实端口告诉宿主。写死端口的 sidecar 在同一台机器上
// 装两份、或端口被别的程序占住时就直接起不来。
server.listen(0, "127.0.0.1", () => {
  const port = server.address().port
  console.log(`clock-sidecar 起来了：pid=${process.pid} 端口=${port}`)
  if (PORT_FILE) {
    // 先写临时文件再 rename：宿主可能正好在轮询这个文件，
    // 半个文件会被解析成一个错误的端口号。
    fs.writeFileSync(`${PORT_FILE}.tmp`, String(port), "utf8")
    fs.renameSync(`${PORT_FILE}.tmp`, PORT_FILE)
  } else {
    console.error("宿主没有给端口文件路径，它将无法发现这个进程")
  }
})

process.on("SIGTERM", () => {
  console.log("收到 SIGTERM，正常退出")
  server.close(() => process.exit(0))
  setTimeout(() => process.exit(0), 500)
})
