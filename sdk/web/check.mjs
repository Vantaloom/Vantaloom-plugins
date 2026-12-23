#!/usr/bin/env node
// 按界面规范检查插件的界面源码（在插件仓库根目录运行：vtl-plugin-check [--since <提交>] [目录…]，不写就是当前目录）。
//
// 查样式令牌、菜单与提示气泡、组件间通信、中英文词典和漏翻的中文，规则见 ui-rules.mjs。
// 领域包里的插件还查有没有伸进别的插件的内部文件：能引用的只有对方的 ui/modules/。
// --since 写上一个发布版的提交：ui/modules/ 里发布过的导出只增不删，少了就不通过。

import fs from "node:fs"
import path from "node:path"
import ts from "typescript"

import { moduleExports, moduleName, removedExports } from "./module-exports.mjs"
import { describe, dictionaryProblems, interfaceProblems, isInterface, styleProblems, stylesheetProblems } from "./ui-rules.mjs"

const IMPORT = /\b(?:from|import)\s*\(?\s*"(\.[^"\n]+)"/g

/** 一个仓库里各个插件的界面目录。 */
function interfaceRoots(repo) {
  const members = path.join(repo, "plugins")
  const found = fs.existsSync(members) ? fs.readdirSync(members).map((id) => `plugins/${id}/ui`) : []
  return ["ui", ...found].filter((dir) => fs.existsSync(path.join(repo, dir)))
}

function insideProblems(repo, root, file, source) {
  const found = []
  for (const match of source.matchAll(IMPORT)) {
    const target = path.relative(repo, path.resolve(repo, path.dirname(file), match[1])).split(path.sep).join("/")
    if (!target.startsWith("plugins/") || target.startsWith(`${root}/`) || /^plugins\/[^/]+\/ui\/modules\//.test(target)) continue
    found.push({ line: source.slice(0, match.index).split("\n").length, text: match[1], message: "别的插件只能引用它的 ui/modules/" })
  }
  return found
}

let count = 0
const problems = []
const args = process.argv.slice(2)
const since = args[0] === "--since" ? args.splice(0, 2)[1] : undefined
for (const repo of args.length > 0 ? args : ["."]) {
  if (since) problems.push(...removedExports(ts, repo, since).map((what) => `已发布的导出不能删，别的插件还在引用：${what}`))
  for (const root of interfaceRoots(repo)) {
    for (const entry of fs.readdirSync(path.join(repo, root), { recursive: true })) {
      const file = `${root}/${entry.split(path.sep).join("/")}`
      if (!/\.(tsx?|css)$/.test(file) || (!file.endsWith(".css") && !isInterface(file))) continue
      const source = fs.readFileSync(path.join(repo, file), "utf8")
      const found = file.endsWith(".css")
        ? stylesheetProblems(source)
        : [
            ...styleProblems(source),
            ...insideProblems(repo, root, file, source),
            ...(moduleName(file) ? moduleExports(ts, file, source).problems : []),
            ...(path.basename(file) === "i18n.ts" ? dictionaryProblems(ts, file, source) : interfaceProblems(ts, file, source)),
          ]
      problems.push(...describe(file, found))
      count += 1
    }
  }
}
if (problems.length > 0) {
  console.error(`${problems.length} 处不合规范：\n${problems.join("\n")}`)
  process.exit(1)
}
console.log(`界面规范：${count} 个文件，没有问题`)
