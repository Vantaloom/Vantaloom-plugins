#!/usr/bin/env node
// sidecar-stdio 示例进程。
//
// 协议 = stdin/stdout 上的 JSON-lines（换行分隔，每行一个 JSON 对象）。
//
//   宿主 → 子进程：{"id":1,"method":"initialize","params":{…}}
//                  {"id":2,"method":"invokeTool","params":{"tool":"…","args":{…},…}}
//                  {"id":3,"method":"shutdown"}
//   子进程 → 宿主：{"id":1,"result":{…}}  /  {"id":1,"error":{"message":"…"}}
//                  {"method":"log","params":{"level":"info","message":"…"}}   ← 通知，无 id
//
// **stdout 是协议线，不是日志线。** 想打日志走 stderr，或者发一条 log 通知。
// 往 stdout 写非协议内容会被宿主当成协议污染记一条 warn —— 这正是真实世界里
// 最常见的 sidecar 故障（某个库不打招呼就 console.log 了一句）。

import process from "node:process"

const PLUGIN_ID = process.env.VANTALOOM_SIDECAR_PLUGIN_ID ?? "(unknown)"
const started = Date.now()
let echoes = 0

function send(payload) {
  process.stdout.write(JSON.stringify(payload) + "\n")
}

function log(level, message) {
  send({ method: "log", params: { level, message } })
}

// ── 方法实现 ────────────────────────────────────────────────────────────

const methods = {
  // 就绪 = initialize 在就绪窗口内成功返回。宿主据此判定进程可用，
  // 并校验这里报的工具集**覆盖**清单声明的工具（清单才是「有哪些工具」的唯一真源，
  // 进程只负责「它们怎么行为」）。
  initialize(params) {
    log("info", `echo-sidecar 起来了：pid=${process.pid} 宿主=${params?.hostVersion ?? "?"}`)
    return { tools: ["sidecar_echo", "sidecar_stats", "sidecar_crash"] }
  },

  invokeTool(params) {
    const tool = params?.tool
    const args = params?.args ?? {}
    switch (tool) {
      case "sidecar_echo": {
        echoes += 1
        const text = typeof args.text === "string" ? args.text : ""
        return { content: `[pid ${process.pid}] ${text}` }
      }
      case "sidecar_stats": {
        const uptime = Math.round((Date.now() - started) / 1000)
        return {
          content: `pid=${process.pid} 已存活 ${uptime}s，处理过 ${echoes} 次 echo。\n` +
            `插件 id=${PLUGIN_ID}`,
        }
      }
      case "sidecar_crash": {
        // 故意崩溃：验收「崩溃 → 退避 → 重启 → 面板上重启次数 +1、最近退出码 =7」
        // 这条链路。先把话说完再退出，否则宿主只会看到一个没有解释的 EOF。
        log("warn", "收到 sidecar_crash：这个进程要故意退出了（退出码 7）")
        setTimeout(() => process.exit(7), 50)
        return { content: "这个 sidecar 进程会在 50ms 后以退出码 7 崩掉。宿主应当退避后重启它。" }
      }
      default:
        throw new Error(`未知工具：${tool}`)
    }
  },

  shutdown() {
    log("info", "收到 shutdown，正常退出")
    setTimeout(() => process.exit(0), 10)
    return {}
  },
}

// ── 主循环 ──────────────────────────────────────────────────────────────

let buffer = ""
process.stdin.setEncoding("utf8")
process.stdin.on("data", (chunk) => {
  buffer += chunk
  let index = buffer.indexOf("\n")
  while (index >= 0) {
    const line = buffer.slice(0, index).trim()
    buffer = buffer.slice(index + 1)
    index = buffer.indexOf("\n")
    if (line) {
      handle(line)
    }
  }
})

// 宿主关掉 stdin 就是「你可以走了」。不处理这件事的 sidecar 会在宿主退出后变成孤儿，
// 只能靠宿主下次启动时的孤儿回收来收拾。
process.stdin.on("end", () => process.exit(0))

function handle(line) {
  let message
  try {
    message = JSON.parse(line)
  } catch {
    process.stderr.write(`收到非 JSON 的一行，已忽略：${line.slice(0, 200)}\n`)
    return
  }
  const { id, method, params } = message
  const impl = methods[method]
  if (!impl) {
    if (id !== undefined) {
      send({ id, error: { message: `未知方法：${method}` } })
    }
    return
  }
  try {
    const result = impl(params)
    if (id !== undefined) {
      send({ id, result })
    }
  } catch (error) {
    if (id !== undefined) {
      send({ id, error: { message: String(error?.message ?? error) } })
    }
  }
}
