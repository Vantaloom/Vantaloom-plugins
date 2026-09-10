// 快译示例插件 v2 —— model 权限 + VTL 表单 + tabs + md 原始块。
//
// 演示点：
//  - permissions.model:["summary"]：插件只被授予摘要模型；
//    vantaloom.model.complete 的 modelRef 超出授权集会被宿主拒绝
//    （异常可 catch，本插件把它转成视图上的一块 note）；
//  - VTL 表单：`[ta n:text]` + `[sel n:target]`，提交时两个 `n:` 值一次性
//    交给动作 translate（payload = {text, target}）；
//  - 结果用 `[tabs]` 分「译文 / 原文」两页，译文走 `[md]` 原始块（保留 markdown
//    格式），原文是翻译当时的输入快照；
//  - 失败路径（空输入/模型报错/空返回）推带 note 的视图，不抛裸错；
//  - $init：pane 空态自举时推出只有表单与提示语的空态视图。
//
// ⚠️ **原始块的闭合标签必须从内容里剔掉**：`md`/`code` 进入后只找自己的闭合标签，
// 模型或用户的文本里恰好出现 `[/md]` 就会把视图从中间截断。这不是理论风险——
// 让模型翻译一段讲 VTL 的文字就会撞上。

const TARGETS = ["中文", "英文", "日文"];

// —— VTL 文本小工具 ——
function q(value) {
  const text = value === undefined || value === null ? "" : String(value);
  return '"' + text.replace(/\\/g, "\\\\").replace(/"/g, '\\"') + '"';
}
function t(value) {
  const text = value === undefined || value === null ? "" : String(value);
  return text.replace(/\[/g, "\\[").replace(/\]/g, "\\]");
}
// 原始块内容：不解转义，只需要拆掉可能提前闭合它的记号。
function rawBlock(tag, value) {
  const text = value === undefined || value === null ? "" : String(value);
  return text.split("[/" + tag + "]").join("[ /" + tag + "]");
}

function normalizeTarget(target) {
  const value = String(target || "").trim();
  return TARGETS.indexOf(value) >= 0 ? value : "中文";
}

// 执行翻译，返回视图模型：成功带 result/source/target，失败带 error。
function translateModel(text, target) {
  const source = String(text || "").trim();
  const lang = normalizeTarget(target);
  if (!source) {
    return { error: "请输入要翻译的原文。", target: lang };
  }

  let result = "";
  try {
    // 宿主 API 同步返回；modelRef 显式点名授权集里的 summary。
    result = vantaloom.model.complete({
      system:
        "你是翻译引擎。把用户给出的内容翻译成" + lang +
        "，只输出译文本身；原文里的 markdown 格式（标题/列表/代码块等）原样保留，" +
        "不要任何解释或前后缀。",
      prompt: source,
      modelRef: "summary",
    });
  } catch (e) {
    return { error: "翻译失败：" + String((e && e.message) || e), source: source, target: lang };
  }
  if (!String(result || "").trim()) {
    return { error: "模型没有返回内容，请重试。", source: source, target: lang };
  }
  return { result: result, source: source, target: lang };
}

// 视图模型 → VTL 文本。
function renderTranslate(model) {
  const target = normalizeTarget(model.target);
  const parts = [];
  parts.push("[card tt:快译]");

  if (model.error) {
    parts.push("[note v:err tt:翻译失败]");
    parts.push("[p " + t(model.error) + "]");
    parts.push("[/note]");
  } else if (model.result) {
    parts.push("[row]");
    parts.push("[badge tx:" + q("译入 " + target) + " v:accent]");
    parts.push("[small " + t("原文 " + String(model.source || "").length + " 字") + "]");
    parts.push("[/row]");
    parts.push("[tabs]");
    parts.push("[tab tt:译文]");
    parts.push("[md]" + rawBlock("md", model.result) + "[/md]");
    parts.push("[/tab]");
    parts.push("[tab tt:原文]");
    parts.push("[md]" + rawBlock("md", model.source) + "[/md]");
    parts.push("[/tab]");
    parts.push("[/tabs]");
  } else {
    parts.push("[empty tx:\"输入原文、选择目标语言，点「翻译」。\"]");
  }

  parts.push("[hr]");
  parts.push("[form sub:translate]");
  parts.push("[ta n:text ph:\"要翻译的原文\" rows:4 val:" + q(model.source || "") + " req]");
  parts.push("[sel n:target opts:" + q(TARGETS.join(",")) + " val:" + q(target) + "]");
  parts.push("[btn tx:翻译 typ:submit v:primary]");
  parts.push("[/form]");
  parts.push("[/card]");
  return parts.join("\n");
}

function pushView(model, instance) {
  vantaloom.view("translate", renderTranslate(model), {
    title: "快译",
    instance: instance || "default",
  });
}

vantaloom.tool("translate_text", async ({ text, target }) => {
  const model = translateModel(text, target);

  // 视图推送失败（如事件权限被收回）不影响工具结果。
  try {
    pushView(model);
  } catch (e) {
    vantaloom.log("warn", "推送快译视图失败: " + String(e));
  }

  if (model.error) return model.error;
  return "已翻译为" + model.target + "：\n\n" + model.result;
});

// 动作回路：translate（表单提交）/ $init 与 $refresh（pane 空态自举与刷新）。
vantaloom.viewAction("translate", async (action, payload, ctx) => {
  const instance = (ctx && ctx.instance) || "default";

  if (action === "$init" || action === "$refresh") {
    pushView({}, instance);
    return;
  }
  if (action === "translate") {
    pushView(translateModel(payload && payload.text, payload && payload.target), instance);
    return;
  }
  vantaloom.log("warn", "未处理的视图动作: " + action);
});
