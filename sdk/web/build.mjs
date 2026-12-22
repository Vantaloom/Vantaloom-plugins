#!/usr/bin/env node
// 打包插件界面（在插件目录里运行：vtl-plugin-build [--watch]）。
//
//   ui/index.tsx（或 .ts）→ web/index.mjs   入口：报出要用哪些宿主模块，再载入正文
//                            web/*-<哈希>.mjs 正文与按需载入的块
//                            web/style.css   用到的 Tailwind 工具类 + 源码里 import 的 .css
//   ui/modules/<目录>/<文件>.ts(x)          给别的插件用的模块，别人写 @vantaloom/plugin-sdk/plugins/<目录>/<文件>
//                          → web/modules/<目录>/<文件>.mjs，web/modules.json 记着各要哪些宿主模块
//
// 公开面里的模块（surface.json：组件库、shared、各插件的 api 与扩展点、React、cordis）运行时用工作台的那一份，
// 不打进包；其余 npm 包打进包。引用公开面之外的 @vantaloom 模块直接报错。

import fs from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"

import { compile, optimize, Polyfills } from "@tailwindcss/node"
import { Scanner } from "@tailwindcss/oxide"
import * as esbuild from "esbuild"

const HERE = path.dirname(fileURLToPath(import.meta.url))
const SURFACE = JSON.parse(fs.readFileSync(path.join(HERE, "surface.json"), "utf8"))
const ALIASES = { "react-dom/client": "react-dom", "react/jsx-dev-runtime": "react/jsx-runtime" }
const HOST_SCOPE = /^(react|react-dom|cordis|@vantaloom\/(plugin-sdk|ui|workbench-kernel))(\/|$)/

const isHostModule = (spec) => (SURFACE.modules[ALIASES[spec] ?? spec]?.values.length ?? 0) > 0

const PACKAGE_MODULES = "@vantaloom/plugin-sdk/plugins/"

/** 这个插件给别的插件用的模块：<目录>/<文件> → 源文件。 */
function ownModules(root) {
  const base = path.join(root, "ui", "modules")
  const found = new Map()
  for (const file of fs.existsSync(base) ? fs.readdirSync(base, { recursive: true }) : []) {
    if (!/\.tsx?$/.test(file) || /\.(test|d)\.tsx?$/.test(file)) continue
    const name = file.split(path.sep).join("/").replace(/\.tsx?$/, "")
    if (!/^[a-z0-9][a-z0-9-]*\/[a-z0-9][a-z0-9-]*$/.test(name)) throw new Error(`ui/modules/${name} 应为 <目录>/<文件>，只用小写字母、数字和连字符`)
    found.set(name, path.join(base, file))
  }
  return found
}

const readManifest = (dir) => JSON.parse(fs.readFileSync(path.join(dir, "plugin.json"), "utf8"))

/** 整个包的清单：领域包里的插件在 plugins/<插件 ID>/，接口版本和依赖写在包的根清单里。 */
function packageManifest(root) {
  const own = readManifest(root)
  const outer = path.resolve(root, "../..")
  if (path.basename(path.dirname(root)) !== "plugins" || !fs.existsSync(path.join(outer, "plugin.json"))) return own
  const suite = readManifest(outer)
  return suite.kind === "suite" && suite.plugins.includes(own.id) ? suite : own
}

/** 别的插件包提供的模块：同一个领域包里的，或 requires 写明了那个包。是哪个包、有没有这个模块，安装和载入时才知道。 */
const mayImportPackages = (manifest) => manifest.kind === "suite" || Object.keys(manifest.requires ?? {}).length > 0

/** 宿主提供的模块留在外面；只有类型的模块、公开面之外的模块按值引用时报错。 */
const hostModules = (own, manifest) => ({
  name: "vtl-host-modules",
  setup(build) {
    build.onResolve({ filter: HOST_SCOPE }, ({ path: spec, kind, resolveDir }) => {
      if (kind === "import-rule" || kind === "url-token") return
      const mine = spec.startsWith(PACKAGE_MODULES) && own.get(spec.slice(PACKAGE_MODULES.length))
      if (mine) return { path: mine }
      const packaged = spec.startsWith(PACKAGE_MODULES) && !SURFACE.modules[spec]
      if (packaged ? !mayImportPackages(manifest) : !isHostModule(spec)) {
        const hint = packaged ? "由别的插件包提供的，要在 plugin.json 的 requires 里写上那个包" : "或者只有类型、要用 import type"
        return { errors: [{ text: `${spec} 不在插件公开面里（接口 ${SURFACE.api}，清单见 SURFACE.md），${hint}` }] }
      }
      // 打进包里的 CommonJS 包用 require 引 React：绕一层 ESM 转给宿主那一份。
      if (kind === "require-call") return { path: spec, namespace: "vtl-host-cjs", pluginData: resolveDir }
      return { path: ALIASES[spec] ?? spec, external: true }
    })
    build.onLoad({ filter: /.*/, namespace: "vtl-host-cjs" }, ({ path: spec }) => ({
      contents: `export * from ${JSON.stringify(spec)}`,
      loader: "js",
    }))
  },
})

/** 插件自己没装的包（契约、protobuf 运行时、图标……）用这份 SDK 装的。 */
const sdkPackages = {
  name: "vtl-sdk-packages",
  setup(build) {
    build.onResolve({ filter: /^[^./\\]/ }, ({ path: spec, kind, resolveDir, pluginData }) => {
      if (kind === "entry-point" || pluginData === "vtl-resolved" || /^[a-z]+:/i.test(spec)) return
      const name = spec.split("/").slice(0, spec.startsWith("@") ? 2 : 1).join("/")
      let dir = resolveDir
      while (!fs.existsSync(path.join(dir, "node_modules", name))) {
        const parent = path.dirname(dir)
        if (parent === dir) return build.resolve(spec, { resolveDir: HERE, kind, pluginData: "vtl-resolved" })
        dir = parent
      }
    })
  },
}

/** 一个输出文件静态带出来的全部宿主模块。 */
function hostImports(outputs, file, seen = new Set(), found = new Set()) {
  if (seen.has(file)) return found
  seen.add(file)
  for (const item of outputs[file].imports) {
    if (item.kind === "dynamic-import") continue
    if (item.external) found.add(item.path)
    else hostImports(outputs, item.path, seen, found)
  }
  return found
}

async function buildStyles(root, ownCss) {
  const input = [
    "@layer theme, base, components, utilities;",
    '@import "tailwindcss/theme.css" layer(theme);',
    '@import "tailwindcss/utilities.css" layer(utilities) source(none);',
    '@import "./theme.css";',
    ownCss,
  ].join("\n")
  const compiler = await compile(input, { base: HERE, onDependency: () => {}, polyfills: Polyfills.None })
  const scanner = new Scanner({ sources: [{ base: path.join(root, "ui"), pattern: "**/*", negated: false }] })
  return optimize(compiler.build(scanner.scan()), { minify: true }).code
}

/** 打包一次，返回写出的文件（相对 web/）。 */
export async function buildPlugin(root) {
  const entry = ["index.tsx", "index.ts"].map((name) => path.join(root, "ui", name)).find((file) => fs.existsSync(file))
  if (!entry) throw new Error(`${root} 里没有 ui/index.tsx 或 ui/index.ts`)
  const own = ownModules(root)
  const result = await esbuild.build({
    absWorkingDir: root,
    entryPoints: { main: entry, ...Object.fromEntries([...own].map(([name, file]) => [name.replace("/", "."), file])) },
    outdir: "web",
    entryNames: "[name]-[hash]",
    chunkNames: "[name]-[hash]",
    assetNames: "[name]-[hash]",
    outExtension: { ".js": ".mjs" },
    bundle: true,
    splitting: true,
    format: "esm",
    platform: "browser",
    target: ["chrome111", "safari16.4"],
    jsx: "automatic",
    minify: true,
    legalComments: "none",
    charset: "utf8",
    metafile: true,
    write: false,
    define: { "process.env.NODE_ENV": '"production"' },
    loader: { ".svg": "file", ".png": "file", ".webp": "file", ".woff2": "file", ".ttf": "file", ".wasm": "file" },
    plugins: [hostModules(own, packageManifest(root)), sdkPackages],
    // 只看这里写的选项：插件 tsconfig 的 paths 是给类型检查用的，会绕开包的 exports。
    tsconfigRaw: "{}",
    logLevel: "silent",
  })
  const { outputs } = result.metafile
  const names = Object.keys(outputs)
  const builtFrom = (file) =>
    names.find((name) => name.endsWith(".mjs") && outputs[name].entryPoint && path.resolve(root, outputs[name].entryPoint) === file)
  const main = builtFrom(entry)
  const needed = hostImports(outputs, main)
  const modules = [...own].sort().map(([name, file]) => ({ name, output: builtFrom(file), needs: hostImports(outputs, builtFrom(file)) }))
  // 不管从正文还是从哪个模块进来，都已经备好的。
  const always = modules.reduce((common, { needs }) => common.filter((spec) => needs.has(spec)), [...needed])
  const files = new Map()
  let ownCss = ""
  for (const file of result.outputFiles) {
    const name = path.relative(path.join(root, "web"), file.path).split(path.sep).join("/")
    if (name.endsWith(".css")) {
      ownCss += file.text
      continue
    }
    let text = name.endsWith(".mjs") ? file.text : undefined
    if (text !== undefined) {
      // 按需载入的块要用正文没报过的宿主模块：载入那一块之前先备好。
      for (const item of outputs[`web/${name}`].imports) {
        if (item.kind !== "dynamic-import" || item.external) continue
        const extra = [...hostImports(outputs, item.path)].filter((spec) => !always.includes(spec)).sort()
        if (extra.length === 0) continue
        const call = `import("./${path.posix.basename(item.path)}")`
        if (!text.includes(call)) throw new Error(`${name} 里找不到 ${call}`)
        text = text.replaceAll(call, `globalThis.__VANTALOOM_HOST_SDK__.load(${JSON.stringify(extra)}).then(()=>${call})`)
      }
    }
    files.set(name, text ?? file.contents)
  }
  files.set(
    "index.mjs",
    `export const hostModules = ${JSON.stringify([...needed].sort())};\nexport const load = () => import("./${path.posix.basename(main)}");\n`
  )
  for (const { name, output } of modules) {
    if (outputs[output].exports.includes("default")) throw new Error(`ui/modules/${name} 不能有 default 导出，给它起个名字`)
    files.set(`modules/${name}.mjs`, `export * from "../../${path.posix.basename(output)}";\n`)
  }
  if (modules.length > 0) files.set("modules.json", JSON.stringify(Object.fromEntries(modules.map(({ name, needs }) => [name, [...needs].sort()]))))
  files.set("style.css", await buildStyles(root, ownCss))

  checkManifest(root)
  const web = path.join(root, "web")
  fs.rmSync(web, { recursive: true, force: true })
  for (const [name, content] of files) {
    fs.mkdirSync(path.dirname(path.join(web, name)), { recursive: true })
    fs.writeFileSync(path.join(web, name), content)
  }
  return [...files].map(([name, content]) => ({ name, bytes: Buffer.byteLength(content) }))
}

function checkManifest(root) {
  const frontend = readManifest(root).frontend ?? {}
  if (frontend.entry !== "web/index.mjs" || frontend.css !== "web/style.css") {
    throw new Error(`plugin.json 的 frontend 应为 { "entry": "web/index.mjs", "css": "web/style.css" }，现在是 ${JSON.stringify(frontend)}`)
  }
  const manifest = packageManifest(root)
  if (!manifest.api) throw new Error(`plugin.json 没有写 api，这份 SDK 是 "${SURFACE.api}"`)
  const [major, minor] = SURFACE.api.split(".").map(Number)
  const [m, n] = manifest.api.split(".").map(Number)
  if (m !== major || n > minor) throw new Error(`plugin.json 的 api 是 ${manifest.api}，这份 SDK 是 ${SURFACE.api}`)
}

function report(files) {
  const total = files.reduce((n, file) => n + file.bytes, 0)
  console.log(`[plugin-build] ${files.length} 个文件，${(total / 1024).toFixed(1)} KB`)
}

if (process.argv[1] && fs.realpathSync(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const root = process.cwd()
  const run = async () => {
    try {
      report(await buildPlugin(root))
      return true
    } catch (err) {
      console.error(`[plugin-build] ${err instanceof Error ? err.message : err}`)
      return false
    }
  }
  const ok = await run()
  if (!process.argv.includes("--watch")) process.exit(ok ? 0 : 1)
  let timer
  fs.watch(path.join(root, "ui"), { recursive: true }, () => {
    clearTimeout(timer)
    timer = setTimeout(run, 80)
  })
}
