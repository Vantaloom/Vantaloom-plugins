// 插件给别的插件用的界面模块（ui/modules/<目录>/<文件>）导出了哪些名字。
//
// 别的插件按名字引用，少一个就整块载入失败，所以发布过的只增不删。名字从源码直接读，类型也算。

import { execFileSync } from "node:child_process"
import fs from "node:fs"
import path from "node:path"

const MODULE = /^(?:plugins\/[^/]+\/)?ui\/modules\/(.+)\.tsx?$/

/** 模块文件的名字（<目录>/<文件>）；不是模块就答空。 */
export const moduleName = (file) => (/\.(test|d)\.tsx?$/.test(file) ? undefined : MODULE.exec(file)?.[1])

/** 一个模块的导出，和写法上的问题：`export *` 和默认导出看不出名字，别人也没法按名字引用。 */
export function moduleExports(ts, file, source) {
  const tree = ts.createSourceFile(file, source, ts.ScriptTarget.Latest, true)
  const names = new Set()
  const problems = []
  const refuse = (node, text) =>
    problems.push({ line: tree.getLineAndCharacterOfPosition(node.getStart()).line + 1, text, message: "给别人用的模块要逐个写出导出的名字" })
  const bound = (name) => {
    if (ts.isIdentifier(name)) names.add(name.text)
    else for (const item of name.elements) if (!ts.isOmittedExpression(item)) bound(item.name)
  }
  for (const node of tree.statements) {
    if (ts.isExportAssignment(node)) refuse(node, "export default")
    else if (ts.isExportDeclaration(node)) {
      if (!node.exportClause) refuse(node, "export *")
      else if (ts.isNamespaceExport(node.exportClause)) names.add(node.exportClause.name.text)
      else for (const item of node.exportClause.elements) names.add(item.name.text)
    } else if (node.modifiers?.some((item) => item.kind === ts.SyntaxKind.ExportKeyword)) {
      if (node.modifiers.some((item) => item.kind === ts.SyntaxKind.DefaultKeyword)) refuse(node, "export default")
      else if (ts.isVariableStatement(node)) for (const item of node.declarationList.declarations) bound(item.name)
      else names.add(node.name.text)
    }
  }
  return { names, problems }
}

/** 某次提交里有、现在的文件里没有了的导出。模块在领域包的插件之间搬动不算，别人引用的名字没变。 */
export function removedExports(ts, repo, commit) {
  const git = (...args) => execFileSync("git", ["-C", repo, ...args], { encoding: "utf8", maxBuffer: 1 << 28 })
  const now = new Map()
  const tracked = git("ls-files", "-z", "--cached", "--others", "--exclude-standard").split("\0")
  for (const file of new Set(tracked)) {
    const name = moduleName(file)
    if (name && fs.existsSync(path.join(repo, file))) now.set(name, moduleExports(ts, file, fs.readFileSync(path.join(repo, file), "utf8")).names)
  }
  const gone = []
  for (const file of git("ls-tree", "-r", "-z", "--name-only", commit).split("\0")) {
    const name = moduleName(file)
    if (!name) continue
    if (!now.has(name)) gone.push(`模块 ${name}`)
    else for (const item of moduleExports(ts, file, git("show", `${commit}:${file}`)).names) if (!now.get(name).has(item)) gone.push(`${name} 的 ${item}`)
  }
  return gone
}
