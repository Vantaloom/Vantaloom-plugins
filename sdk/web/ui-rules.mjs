// 界面规范里能从源码看出来的部分（docs/ui-standards.md）。主仓的检查和独立仓用的 check.mjs 都按这里的规则。
//
// 例外写在违规的那一行或它的上一行，带上原因：
//   /* style-allow: … */  样式    /* hint-allow: … */  原生提示    /* i18n-allow: … */  不进词典的中文

const VARIANTS = String.raw`(?<![\w/-])(?:[\w-]+(?:\[[^\]\s]*\])?:)*`
const TIERS = new Set(["0", "80", "150", "250", "400"])
/** 思考强度滑块的拇指：14px 小圆钮，float 档对它太重。 */
const THUMB_SHADOW = "shadow-[0_1px_4px_rgba(0,0,0,0.28)]"

const STYLES = [
  {
    // <10px 的极小字（色块角标、日历格里的计数）、≥40px 的展示字和随父级缩放的 em 不在阶梯里。
    pattern: /(?<![\w/-])text-\[(\d+(?:\.\d+)?)(px|rem|em)\]/g,
    allow: ([, value, unit]) => unit === "em" || Number(value) * (unit === "rem" ? 16 : 1) < 10 || Number(value) * (unit === "rem" ? 16 : 1) >= 40,
    message: "字号用 text-micro(10) / text-caption(11) / text-label(12) / text-body(13) / text-reading(14) / text-lead(15)，或带行高的 text-xs / text-sm / text-base / text-xl(16) / text-headline(20)",
  },
  {
    // 1px 是细条、刻度的收口。
    pattern: /(?<![\w/-])rounded(?:-(?:tl|tr|br|bl|ss|se|es|ee|t|r|b|l|s|e))?-\[(\d+(?:\.\d+)?)(px|rem)\]/g,
    allow: ([, value, unit]) => value === "1" && unit === "px",
    message: "圆角用 rounded-sm(≈4) / md(≈5.6) / lg(7) / xl(≈8.4) / 2xl(≈9.8)，令牌随主题缩放，像素值不会",
  },
  {
    pattern: /(?<![\w/-])shadow-\[\d[^\]]*\]/g,
    allow: ([text]) => text === THUMB_SHADOW,
    message: "投影用 shadow-raised / shadow-float / shadow-overlay，新档位加到 app/tokens.css 的 --elevation-*",
  },
  {
    pattern: new RegExp(`${VARIANTS}shadow-(?:md|lg|xl|2xl)(?![\\w-])`, "g"),
    message: "投影用 shadow-raised（悬停的卡片、小工具条）/ shadow-float（菜单、弹层、停靠面板）/ shadow-overlay（对话框、画中画），自带的几档在深色主题下看不见",
  },
  {
    pattern: /(?<![\w/-])z-\[\d+\]/g,
    message: "跨组件的浮层写 z-(--z-palette) 这类名字（app/tokens.css 的 --z-*），组件内部用 z-0/10/20/30",
  },
  {
    pattern: new RegExp(`${VARIANTS}(?:text|bg|border(?:-[trblxy])?|ring|fill|stroke|outline|decoration)-(?:amber|yellow|emerald|green|red|rose|sky|blue)-\\d{2,3}(?:\\/\\d+)?(?![\\w-])`, "g"),
    message: "状态色用 success / warning / destructive / info：文字和图标用 text-warning-ink 这类墨色，底、描边、圆点用 bg-warning、border-warning/40",
  },
  {
    pattern: new RegExp(`${VARIANTS}duration-(\\d+|\\[[^\\]]*\\])(?![\\w-])`, "g"),
    allow: ([, value]) => TIERS.has(value),
    message: "时长四档：80（按压）/ 150（悬停、颜色、退场）/ 250（进场、展开、位置变化）/ 400（抽屉、整页、进度）",
  },
  {
    pattern: new RegExp(`${VARIANTS}ease-(\\[[^\\]]*\\]|in-out)(?![\\w-])`, "g"),
    message: "曲线用 ease-smooth-out（进场、展开、移动）/ ease-standard（屏内从一处移到另一处）/ ease-spring（小件的弹性反馈），退场用 ease-out / ease-in",
  },
  {
    pattern: /(?:transitionTimingFunction|animationTimingFunction|transition|animation)\s*:\s*[`"'][^`"'\n]*cubic-bezier\([^)]*\)/g,
    message: "内联样式里写 var(--motion-ease-smooth-out) 这类令牌",
  },
]

/** 仿真数据和测试不是界面。 */
export const isInterface = (file) => !/(^|\/)mock-[^/]+\.tsx?$|\.(test|d)\.tsx?$/.test(file)

const uncommented = (source) => source.replace(/\/\*[\s\S]*?\*\//g, (block) => block.replace(/[^\n]/g, " ")).replace(/^[^\S\n]*\/\/.*$/gm, "")

function allowance(source, kind) {
  const lines = source.split("\n").map((line) => new RegExp(`${kind}-allow:\\s*\\S`).test(line))
  return (line) => Boolean(lines[line - 1] || lines[line - 2])
}

/** 源码里不合规范的样式写法。 */
export function styleProblems(source) {
  const allowed = allowance(source, "style")
  const code = uncommented(source)
  const found = []
  for (const { pattern, allow, message } of STYLES) {
    for (const match of code.matchAll(pattern)) {
      const line = code.slice(0, match.index).split("\n").length
      if (!allow?.(match) && !allowed(line)) found.push({ line, text: match[0].trim(), message })
    }
  }
  return found
}

/** 样式表里没走令牌的过渡和一次性动画。循环播放的环境动效时长各自定。 */
export function stylesheetProblems(source) {
  const allowed = allowance(source, "style")
  const code = uncommented(source)
  const found = []
  for (const match of code.matchAll(/(?<=^|[;{])(\s*)(transition|animation)(?:-duration|-timing-function)?\s*:\s*([^;{}]*)/g)) {
    const value = match[3].replace(/\s+/g, " ").trim()
    if (/\binfinite\b|!important/.test(value)) continue
    // calc(var(--i) * 40ms) 这类是错峰的延时，不是时长。
    const bare = value.replace(/calc\([^()]*(?:\([^()]*\)[^()]*)*\)/g, "").replace(/var\([^()]*(?:\([^()]*\)[^()]*)*\)/g, "")
    const line = code.slice(0, match.index + match[1].length).split("\n").length
    if (/(?<![\w.-])\d*\.?\d+m?s\b|cubic-bezier\(/.test(bare) && !allowed(line)) {
      found.push({ line, text: value.slice(0, 120), message: "时长和曲线用 var(--motion-duration-instant|quick|enter|long) 与 var(--motion-ease-smooth-out|standard|spring)" })
    }
  }
  return found
}

const HAN = /[一-鿿]/
const SHOWN_FIELD = /^(label|title|description|summary|hint|placeholder|searchPlaceholder)$/
const ELEMENT_NAME = /^(el|elem|element|span|node|div|button|anchor|link|img|cell|row|dom|target|chip|token)/i

/** 菜单、提示气泡、通信方式和漏翻的中文。`ts` 是 typescript。 */
export function interfaceProblems(ts, file, source) {
  const tree = ts.createSourceFile(file, source, ts.ScriptTarget.Latest, true, file.endsWith("x") ? ts.ScriptKind.TSX : ts.ScriptKind.TS)
  const found = []
  const allowedHint = allowance(source, "hint")
  const allowedText = allowance(source, "i18n")
  const lineOf = (node) => tree.getLineAndCharacterOfPosition(node.getStart(tree)).line + 1
  const add = (node, message) => found.push({ line: lineOf(node), text: node.getText(tree).replace(/\s+/g, " ").slice(0, 60), message })
  const hint = (node, message) => {
    if (!allowedHint(lineOf(node))) add(node, message)
  }
  /** 不带界面的 .ts 里也有给界面用的文字：登记项的名称和说明。 */
  const shown = (node) => file.endsWith("x") || (ts.isPropertyAssignment(node.parent) && SHOWN_FIELD.test(node.parent.name.getText(tree)))
  /** 日志，不面向用户。 */
  const forDevelopers = (node) => {
    for (let at = node.parent; at && !ts.isBlock(at) && !ts.isSourceFile(at); at = at.parent) {
      if (ts.isCallExpression(at) && /(\.shell\.record|^console\.(warn|error))$/.test(at.expression.getText(tree))) return true
    }
    return false
  }
  const visit = (node) => {
    if (ts.isIdentifier(node) && /^(DropdownMenu|ContextMenu)(RadioItem|RadioGroup|CheckboxItem)$/.test(node.text)) {
      add(node, "单选、多选、开关用 shared/menu 的 Menu / ContextMenuKit")
    } else if (ts.isJsxAttribute(node) && node.name.getText(tree) === "title" && /^[a-z]/.test(node.parent.parent.tagName.getText(tree))) {
      hint(node, "不写原生 title=，用 shared/hint 的 <Hint>")
    } else if ((ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) && node.tagName.getText(tree) === "TooltipProvider") {
      hint(node.tagName, "全局只有一个 TooltipProvider，已在外框里")
    } else if (ts.isNewExpression(node) && ["Context", "CordisContext"].includes(node.expression.getText(tree))) {
      add(node, "不新建 Context，用插件拿到的 ctx 或 ctx.isolate(...)")
    } else if ((ts.isNewExpression(node) && node.expression.getText(tree) === "CustomEvent") || (ts.isCallExpression(node) && node.expression.getText(tree) === "window.dispatchEvent")) {
      add(node, "组件之间不用 DOM 事件通信，用 ctx.emit / ctx.on")
    } else if (ts.isCallExpression(node) && /\.setAttribute$/.test(node.expression.getText(tree)) && node.arguments[0]?.text === "title") {
      hint(node, "不设置原生 title，用 shared/hint 的 <Hint>")
    } else if (
      ts.isBinaryExpression(node) && node.operatorToken.kind === ts.SyntaxKind.EqualsToken && ts.isPropertyAccessExpression(node.left) &&
      node.left.name.text === "title" && ELEMENT_NAME.test(node.left.expression.getText(tree))
    ) {
      hint(node, "不设置原生 title，用 shared/hint 的 <Hint>")
    } else if (
      HAN.test(node.text ?? "") &&
      (ts.isJsxText(node) || ts.isStringLiteralLike(node) || ts.isTemplateHead(node) || ts.isTemplateMiddleOrTemplateTail(node)) &&
      shown(node) &&
      !allowedText(lineOf(node)) && !forDevelopers(node)
    ) {
      add(node, "界面文案进 i18n.ts")
    }
    ts.forEachChild(node, visit)
  }
  visit(tree)
  return found
}

/** 词典的中英文键一一对应，没有空的。 */
export function dictionaryProblems(ts, file, source) {
  const tree = ts.createSourceFile(file, source, ts.ScriptTarget.Latest, true)
  const found = []
  let dictionaries = 0
  const literal = (node) => (ts.isAsExpression(node) || ts.isSatisfiesExpression(node) ? node.expression : node)
  const entries = (object) => new Map(object.properties.filter((p) => ts.isPropertyAssignment(p) && !ts.isComputedPropertyName(p.name)).map((p) => [p.name.text, literal(p.initializer)]))
  const visit = (node) => {
    if (!ts.isObjectLiteralExpression(node)) return void ts.forEachChild(node, visit)
    const all = entries(node)
    const [zh, en] = ["zh", "en"].map((name) => all.get(name)).map((value) => value && ts.isObjectLiteralExpression(value) && value)
    if (!zh && !en) return void ts.forEachChild(node, visit)
    dictionaries += 1
    const line = tree.getLineAndCharacterOfPosition(node.getStart(tree)).line + 1
    if (!zh || !en) return void found.push({ line, text: zh ? "en" : "zh", message: "词典缺一种语言" })
    const sides = { zh: entries(zh), en: entries(en) }
    for (const [name, other] of [["zh", "en"], ["en", "zh"]]) {
      for (const [key, value] of sides[name]) {
        const at = tree.getLineAndCharacterOfPosition(value.getStart(tree)).line + 1
        if (!sides[other].has(key)) found.push({ line: at, text: key, message: `${other} 里没有这个键` })
        if (value.text === "") found.push({ line: at, text: key, message: "文案是空的" })
      }
    }
  }
  visit(tree)
  if (dictionaries === 0) found.push({ line: 1, text: file, message: "没有找到 zh / en 词典" })
  return found
}

export const describe = (file, problems) => problems.map(({ line, text, message }) => `${file}:${line}  ${text}  ——${message}`)
