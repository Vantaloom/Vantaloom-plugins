import { tagHighlighter, tags as t } from "@lezer/highlight";
function languageIndentsWithTab(language) {
  return language === "json" || language === "yaml" || language === "markdown";
}
const LOADERS = {
  json: () => import("@codemirror/lang-json").then((mod) => mod.json()),
  markdown: () => import("@codemirror/lang-markdown").then((mod) => mod.markdown({ base: mod.markdownLanguage })),
  yaml: () => import("@codemirror/lang-yaml").then((mod) => mod.yaml()),
  properties: () => Promise.all([import("@codemirror/language"), import("@codemirror/legacy-modes/mode/properties")]).then(
    ([language, mode]) => language.StreamLanguage.define(mode.properties)
  )
};
const pendingLanguages = /* @__PURE__ */ new Map();
const readyLanguages = /* @__PURE__ */ new Map();
function readyCodeEditorLanguage(language) {
  return language === "text" ? [] : readyLanguages.get(language);
}
function loadCodeEditorLanguage(language) {
  if (language === "text") return null;
  let pending = pendingLanguages.get(language);
  if (!pending) {
    pending = LOADERS[language]().then((extension) => {
      readyLanguages.set(language, extension);
      return extension;
    });
    pendingLanguages.set(language, pending);
  }
  return pending;
}
const codeEditorHighlighter = tagHighlighter([
  { tag: [t.comment, t.lineComment, t.blockComment, t.docComment], class: "hl-comment" },
  {
    tag: [t.keyword, t.controlKeyword, t.definitionKeyword, t.moduleKeyword, t.operatorKeyword, t.modifier, t.self],
    class: "hl-keyword"
  },
  { tag: [t.string, t.special(t.string), t.character, t.regexp, t.escape], class: "hl-string" },
  { tag: [t.number, t.integer, t.float, t.bool, t.null, t.atom, t.constant(t.name), t.standard(t.name)], class: "hl-constant" },
  {
    tag: [t.function(t.variableName), t.function(t.propertyName), t.function(t.definition(t.variableName))],
    class: "hl-function"
  },
  { tag: [t.typeName, t.className, t.namespace, t.standard(t.typeName), t.labelName], class: "hl-type" },
  { tag: [t.tagName, t.angleBracket], class: "hl-tag" },
  // 键：JSON 的属性名、YAML 的键、properties 的键。
  { tag: [t.attributeName, t.propertyName, t.definition(t.propertyName), t.definition(t.variableName)], class: "hl-attr" },
  { tag: [t.meta, t.processingInstruction, t.documentMeta, t.annotation], class: "hl-meta" },
  { tag: t.heading, class: "hl-heading" },
  { tag: [t.link, t.url], class: "hl-link" },
  { tag: t.monospace, class: "hl-mono" },
  // properties 的值（legacy 模式把它报成 quote）与 Markdown 的引用。
  { tag: t.quote, class: "hl-quote" },
  { tag: [t.list, t.contentSeparator], class: "hl-marker" },
  { tag: t.invalid, class: "hl-deleted" }
]);
export {
  codeEditorHighlighter,
  languageIndentsWithTab,
  loadCodeEditorLanguage,
  readyCodeEditorLanguage
};
