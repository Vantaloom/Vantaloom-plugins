// 快译示例插件 —— model 权限 + 卡片表单 + Tabs + Markdown。
//
// 演示点：
//  - permissions.model:["summary"]：插件只被授予摘要模型；
//    vantaloom.model.complete 的 modelRef 超出授权集会被宿主拒绝
//    （异常可 catch，本插件把它转成卡片上的 Alert）；
//  - 卡面表单：TextArea(bind:source) + Select(bind:target) 的 state 经
//    「翻译」按钮的动作 args 送回插件；
//  - 结果用 Tabs 分「译文 / 原文」两页，译文经 Markdown 原语渲染（保留格式），
//    原文是纯文本快照（data.source 是翻译当时的输入，不跟随输入框变化）；
//  - 失败路径（空输入/模型报错/空返回）推带 error 的卡，不抛裸错；
//  - $init：pane 空态自举时推出只有表单与提示语的空态卡。

const TARGETS = ["中文", "英文", "日文"];

function normalizeTarget(target) {
  const t = String(target || "").trim();
  return TARGETS.indexOf(t) >= 0 ? t : "中文";
}

// 执行翻译，返回卡片视图数据：成功带 result/source/target，失败带 error。
function translateView(text, target) {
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

function pushCard(view, instance) {
  vantaloom.card("translate", view, {
    title: "快译",
    instance: instance || "default",
  });
}

vantaloom.tool("translate_text", async ({ text, target }) => {
  const view = translateView(text, target);

  // 卡片推送失败（如事件权限被收回）不影响工具结果。
  try {
    pushCard(view);
  } catch (e) {
    vantaloom.log("warn", "推送快译卡失败: " + String(e));
  }

  if (view.error) return view.error;
  return "已翻译为" + view.target + "：\n\n" + view.result;
});

// 卡片动作回路：translate（表单提交）/ $init（pane 空态自举）。
vantaloom.cardAction("translate", async (actionId, args, ctx) => {
  const instance = (ctx && ctx.instance) || "default";

  if (actionId === "$init") {
    pushCard({ hint: "输入原文、选择目标语言，点击「翻译」。" }, instance);
    return;
  }
  if (actionId === "translate") {
    pushCard(translateView(args && args.text, args && args.target), instance);
    return;
  }
  vantaloom.log("warn", "未知卡片动作: " + actionId);
});
