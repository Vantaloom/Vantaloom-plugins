import { serveLoopbackPlugin } from "../vantaloom-plugin.mjs"

serveLoopbackPlugin("community.echo-js", async ({ path, body, env }) => ({
  pluginId: env.pluginId,
  runtime: typeof Bun !== "undefined" ? `bun-${Bun.version}` : `node-${process.version}`,
  transport: "loopback-http",
  path,
  echo: body,
}))
