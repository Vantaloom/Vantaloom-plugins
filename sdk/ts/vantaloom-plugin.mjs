// Vantaloom lightweight loopback-http plugin SDK for Node.js & Bun (zero external deps).
// Supports both interpreted execution (`node index.mjs` / `bun index.mjs`) and
// Bun single-file native compilation (`bun build --compile index.mjs --outfile plugin`).
import http from "node:http"

export function readPluginEnv(defaultPluginId = "") {
  return {
    pluginId: process.env.VTL_PLUGIN_ID || defaultPluginId,
    dataDir: process.env.VTL_DATA_DIR || "",
    kernelUrl: (process.env.VTL_KERNEL_URL || "").replace(/\/+$/, ""),
    internalToken: process.env.VTL_INTERNAL_TOKEN || "",
    capabilities: parseCapabilities(process.env.VTL_CAPABILITY_URLS || ""),
  }
}

function parseCapabilities(raw) {
  const out = new Map()
  for (const part of raw.split(",")) {
    const idx = part.indexOf("=")
    if (idx <= 0) continue
    const k = part.slice(0, idx).trim()
    const v = part.slice(idx + 1).trim()
    if (k && v) out.set(k, v)
  }
  return out
}

export async function publishTopic(env, topic, payload) {
  if (!env.kernelUrl) return
  const res = await fetch(`${env.kernelUrl}/vantaloom.kernel.v1.KernelTransportService/PublishTopic`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Vantaloom-Internal-Token": env.internalToken,
    },
    body: JSON.stringify({
      topic,
      payloadJson: typeof payload === "string" ? payload : JSON.stringify(payload),
    }),
  })
  if (!res.ok) {
    throw new Error(`publishTopic(${topic}) HTTP ${res.status}`)
  }
}

export function serveLoopbackPlugin(pluginId, handler) {
  const env = readPluginEnv(pluginId)
  const server = http.createServer(async (req, res) => {
    if (env.internalToken && req.headers["x-vantaloom-internal-token"] !== env.internalToken) {
      res.writeHead(401, { "Content-Type": "application/json" })
      res.end(JSON.stringify({ code: "unauthenticated", message: "invalid internal token" }))
      return
    }
    const chunks = []
    for await (const c of req) chunks.push(c)
    const rawBody = Buffer.concat(chunks)
    let jsonBody = {}
    if (rawBody.length > 0) {
      try {
        jsonBody = JSON.parse(rawBody.toString("utf8"))
      } catch {
        jsonBody = {}
      }
    }
    try {
      const result = await handler({ req, res, env, path: req.url || "/", body: jsonBody, rawBody })
      if (!res.writableEnded) {
        res.writeHead(200, { "Content-Type": "application/json" })
        res.end(JSON.stringify(result ?? {}))
      }
    } catch (err) {
      if (!res.writableEnded) {
        res.writeHead(500, { "Content-Type": "application/json" })
        res.end(JSON.stringify({ code: "internal", message: err?.message || String(err) }))
      }
    }
  })

  server.listen(0, "127.0.0.1", () => {
    const addr = server.address()
    const port = typeof addr === "object" && addr ? addr.port : 0
    process.stdout.write(
      JSON.stringify({
        vtl_ready: true,
        protocol: "vantaloom-plugin",
        transport: "loopback-http",
        addr: `127.0.0.1:${port}`,
      }) + "\n"
    )
  })

  const shutdown = () => {
    server.close(() => process.exit(0))
    setTimeout(() => process.exit(0), 2000).unref()
  }
  process.stdin.resume()
  process.stdin.on("end", shutdown)
  process.stdin.on("close", shutdown)
  process.on("SIGTERM", shutdown)
  process.on("SIGINT", shutdown)
  return server
}
