// 待办清单示例插件 —— storage + 卡片表单 + forEach 列表 + 工具/卡片联动。
//
// 演示点：
//  - 插件私有 KV（vantaloom.storage）持久化待办数据——storage 天然插件私有，
//    不需要声明任何权限；
//  - 声明式卡片的 forEach 列表渲染 + 每行动作按钮（完成/撤销、删除）；
//  - 卡面表单：TextInput bind:newText，「添加」按钮把 {{state.newText}} 作为
//    动作 args 送回插件；
//  - 工具联动：agent 调 todo_add / todo_list 后，同一张卡（同 EventID）原位刷新；
//  - $init：pane 空态自举时直接渲染当前清单。
//
// 声明式卡片没有表达式求值，所以「已完成/未完成」两种形态的差异
// （图标名、按钮文案、文字色调）全部在这里预先算好塞进数据（视图模型模式），
// spec 里只做纯插值。

function loadItems() {
  return vantaloom.storage.get("items") || [];
}

function saveItems(items) {
  vantaloom.storage.set("items", items);
}

// 递增 id，删减清单后也绝不复用旧 id。
function allocId() {
  const n = Number(vantaloom.storage.get("nextId") || 0) + 1;
  vantaloom.storage.set("nextId", n);
  return n;
}

// 把存储态 {id, text, done} 换算成卡片视图数据。
function buildView(items, notice) {
  let doneCount = 0;
  const rows = [];
  for (let i = 0; i < items.length; i++) {
    const it = items[i];
    if (it.done) doneCount++;
    rows.push({
      id: it.id,
      text: it.text,
      icon: it.done ? "check" : "circle",
      textTone: it.done ? "muted" : "default",
      toggleLabel: it.done ? "撤销" : "完成",
    });
  }
  const total = items.length;
  return {
    items: rows,
    total: total,
    doneCount: doneCount,
    percent: total > 0 ? Math.round((doneCount * 100) / total) : 0,
    empty: total === 0,
    error: notice || "",
  };
}

function pushCard(instance, notice) {
  vantaloom.card("todos", buildView(loadItems(), notice), {
    title: "待办清单",
    instance: instance || "default",
  });
}

vantaloom.tool("todo_add", async ({ text }) => {
  const content = String(text || "").trim();
  if (!content) return "待办内容不能为空。";

  const items = loadItems();
  items.push({ id: allocId(), text: content, done: false });
  saveItems(items);

  // 卡片推送失败（如事件权限被收回）不影响工具结果。
  try {
    pushCard();
  } catch (e) {
    vantaloom.log("warn", "推送待办卡失败: " + String(e));
  }
  return "已添加待办：「" + content + "」，当前共 " + items.length + " 条。";
});

vantaloom.tool("todo_list", async () => {
  const items = loadItems();
  try {
    pushCard();
  } catch (e) {
    vantaloom.log("warn", "推送待办卡失败: " + String(e));
  }
  if (items.length === 0) {
    return "待办清单为空（已在对话中推出待办卡片，可直接在卡上添加）。";
  }
  let doneCount = 0;
  const lines = [];
  for (let i = 0; i < items.length; i++) {
    if (items[i].done) doneCount++;
    lines.push((i + 1) + ". [" + (items[i].done ? "x" : " ") + "] " + items[i].text);
  }
  return (
    "共 " + items.length + " 条，" + doneCount + " 条已完成：\n" +
    lines.join("\n") +
    "\n（对话中的待办卡片可直接勾完成/删除/添加）"
  );
});

// 卡片动作回路：add（表单提交）/ toggle / remove / $init。
// 用户可感的问题（空输入、条目已不存在）推带 error 的卡（Alert 分支）提示，
// 而不是抛错变成一条 toast。
vantaloom.cardAction("todos", async (actionId, args, ctx) => {
  const instance = (ctx && ctx.instance) || "default";

  if (actionId === "$init") {
    pushCard(instance);
    return;
  }

  if (actionId === "add") {
    const content = String((args && args.text) || "").trim();
    if (!content) {
      pushCard(instance, "请输入待办内容后再点「添加」。");
      return;
    }
    const items = loadItems();
    items.push({ id: allocId(), text: content, done: false });
    saveItems(items);
    pushCard(instance);
    return;
  }

  if (actionId === "toggle" || actionId === "remove") {
    // args 经插值而来，id 可能是数字或字符串，统一按字符串比较。
    const wanted = args && args.id != null ? String(args.id) : "";
    const items = loadItems();
    let found = false;
    const next = [];
    for (let i = 0; i < items.length; i++) {
      const it = items[i];
      if (String(it.id) === wanted) {
        found = true;
        if (actionId === "toggle") {
          next.push({ id: it.id, text: it.text, done: !it.done });
        }
        // remove：不放进 next 即删除。
      } else {
        next.push(it);
      }
    }
    if (!found) {
      pushCard(instance, "该条目不存在，可能已被删除。");
      return;
    }
    saveItems(next);
    pushCard(instance);
    return;
  }

  vantaloom.log("warn", "未知卡片动作: " + actionId);
});
