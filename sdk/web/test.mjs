// 插件界面单测的运行环境（node --import <SDK>/test.mjs --test "ui/**/*.test.ts"）。
//
// 公开模块里不带界面代码的，SDK 在 testing/ 里放了能直接运行的一份；契约、protobuf 这些包没装时用 SDK 装的；相对引用
// 可以不写扩展名。带界面代码的公开模块在单测里用不了，引用时报错：把要测的逻辑放进不引用它们的文件。

import { existsSync, readFileSync } from "node:fs"
import { register } from "node:module"
import path from "node:path"
import { fileURLToPath, pathToFileURL } from "node:url"

const HERE = path.dirname(fileURLToPath(import.meta.url))
const TESTING = path.join(HERE, "testing")
const PACKAGES = JSON.parse(readFileSync(path.join(HERE, "packages.json"), "utf8"))
const AREAS = [["@/", "app"], ["@vantaloom/plugin-sdk/", "app"], ["@vantaloom/ui/", "ui"], ["@vantaloom/workbench-kernel", "workbench-kernel/index"]]

const firstFile = (base) => [base, `${base}.ts`, `${base}.tsx`, `${base}.js`, path.join(base, "index.ts"), path.join(base, "index.js")]
  .find((file) => path.extname(file) && existsSync(file))

export async function resolve(specifier, context, next) {
  const from = context.parentURL?.startsWith("file:") ? path.dirname(fileURLToPath(context.parentURL)) : undefined
  if (specifier.startsWith(".") && from) {
    const file = firstFile(path.resolve(from, specifier))
    return next(file ? pathToFileURL(file).href : specifier, context)
  }
  const area = AREAS.find(([prefix]) => specifier.startsWith(prefix))
  if (area) {
    const packaged = PACKAGES[specifier.split("@vantaloom/plugin-sdk/plugins/")[1]]
    const file = firstFile(packaged ? path.join(TESTING, packaged.file) : path.join(TESTING, area[1], specifier.slice(area[0].length)))
    if (!file) throw new Error(`${specifier} 带界面代码，单测里用不了。把要测的逻辑放进不引用它的文件`)
    return next(pathToFileURL(file).href, context)
  }
  try {
    return await next(specifier, context)
  } catch (err) {
    if (err.code !== "ERR_MODULE_NOT_FOUND" || /^([./\\]|[a-z]+:)/i.test(specifier)) throw err
    return next(specifier, { ...context, parentURL: pathToFileURL(path.join(HERE, "test.mjs")).href })
  }
}

if (!process.env.__VTL_TEST_MODULES_REGISTERED) {
  process.env.__VTL_TEST_MODULES_REGISTERED = "1"
  register(import.meta.url)
}
