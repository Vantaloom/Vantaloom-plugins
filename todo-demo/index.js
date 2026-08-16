// 待办清单示例插件 v2 —— storage + VTL 表单 + 表格 + 工具/视图联动。
//
// 演示点：
//  - 插件私有 KV（vantaloom.storage）持久化待办数据——storage 天然插件私有，
//    不需要声明任何权限；
//  - VTL 表单：`[form sub:add]` 提交时收集 `n:` 命名的输入值一次性交给动作，
//    不需要「本地 state + bind + args 引用 state」那条三段式；
//  - 表格逐行拼进 DSL 字符串（VTL 没有 forEach，循环写在 JS 里）；
//  - 无参动作：`[btn clk:clear-done]` 触发时 payload 是空对象；
//  - 工具联动：agent 调 todo_add / todo_list 后，同一个视图（同 EventID）原位刷新；
//  - $init：pane 空态自举时直接渲染当前清单。
//
// ⚠️ 一个真实的表达力边界：**`clk:` 按钮不能携带参数**（VTL 的交互标签里没有
// 隐藏字段，`btn` 也没有可用的参数属性）。所以「对第 3 条执行完成」这类**逐条**
// 动作只能走表单：一个 `[input n:id]` + 一个 `[sel n:op]` 组成的「操作」表单，
// 用户填编号选动作。别为了逐行按钮去发明协议——DSL 里表达不出来的东西，
// 就该在 JS 里换一种表达。

// —— VTL 文本小工具（属性加引号并转义；正文里的字面方括号要转义）——
function q(value) {
  const text = value === undefined || value === null ? "" : String(value);
  return '"' + text.replace(/\\/g, "\\\\").replace(/"/g, '\\"') + '"';
}
function t(value) {
  const text = value === undefined || value === null ? "" : String(value);
  return text.replace(/\[/g, "\\[").replace(/\]/g, "\\]");
}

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

// 存储态 {id, text, done} → VTL 文本。notice 非空时在顶部加一块提示。
function renderTodos(items, notice) {
  let doneCount = 0;
  for (let i = 0; i < items.length; i++) {
    if (items[i].done) doneCount++;
  }
  const total = items.length;
  const percent = total > 0 ? Math.round((doneCount * 100) / total) : 0;

  const parts = [];
  parts.push("[card tt:待办清单]");
  if (notice) {
    parts.push("[note v:warn]");
    parts.push("[p " + t(notice) + "]");
    parts.push("[/note]");
  }
  parts.push("[row gap:md]");
  parts.push("[stat l:总数 tx:" + q(total) + "]");
  parts.push("[stat l:已完成 tx:" + q(doneCount) + " v:ok]");
  parts.push("[stat l:待办 tx:" + q(total - doneCount) + " v:accent]");
  parts.push("[/row]");
  parts.push("[progress v:" + q(percent) + " l:完成度 tx:" + q(doneCount + "/" + total) + "]");

  if (total === 0) {
    parts.push("[empty tx:\"还没有待办——用下面的表单添加一条。\"]");
  } else {
    parts.push("[table stripe]");
    parts.push("[tr hd][td 编号][td 状态][td 内容][/tr]");
    for (let i = 0; i < items.length; i++) {
      const item = items[i];
      // 「已完成/未完成」两种形态的差异（图标名、文案）在 JS 里算好——
      // VTL 没有条件表达式，也不需要。
      parts.push(
        "[tr][td " + t(item.id) + "][td " + (item.done ? "已完成" : "进行中") +
        "][td " + t(item.text) + "][/tr]"
      );
    }
    parts.push("[/table]");
  }

  parts.push("[hr]");
  parts.push("[form sub:add]");
  parts.push("[input n:text ph:\"新的待办内容\" req]");
  parts.push("[btn tx:添加 typ:submit v:primary]");
  parts.push("[/form]");

  if (total > 0) {
    parts.push("[sec tt:对某一条执行操作]");
    parts.push("[form sub:apply]");
    parts.push("[input n:id ph:编号 typ:number req]");
    parts.push("[sel n:op opts:\"完成,撤销,删除\" val:完成]");
    parts.push("[btn tx:执行 typ:submit]");
    parts.push("[/form]");
    parts.push("[/sec]");
  }
  if (doneCount > 0) {
    parts.push("[btn tx:\"清除已完成\" clk:clear-done v:danger]");
  }
  parts.push("[/card]");
  return parts.join("\n");
}

function pushView(instance, notice) {
  vantaloom.view("todos", renderTodos(loadItems(), notice), {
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

  // 视图推送失败（如事件权限被收回）不影响工具结果。
  try {
    pushView();
  } catch (e) {
    vantaloom.log("warn", "推送待办视图失败: " + String(e));
  }
  return "已添加待办：「" + content + "」，当前共 " + items.length + " 条。";
});

vantaloom.tool("todo_list", async () => {
  const items = loadItems();
  try {
    pushView();
  } catch (e) {
    vantaloom.log("warn", "推送待办视图失败: " + String(e));
  }
  if (items.length === 0) {
    return "待办清单为空（已在对话中推出待办视图，可直接在上面添加）。";
  }
  let doneCount = 0;
  const lines = [];
  for (let i = 0; i < items.length; i++) {
    if (items[i].done) doneCount++;
    lines.push(items[i].id + ". [" + (items[i].done ? "x" : " ") + "] " + items[i].text);
  }
  return (
    "共 " + items.length + " 条，" + doneCount + " 条已完成：\n" +
    lines.join("\n") +
    "\n（对话中的待办视图可直接添加/完成/删除）"
  );
});

// 动作回路：add（表单提交）/ apply（按编号执行完成·撤销·删除）/ clear-done
// （无参按钮）/ $init（pane 空态自举）。
// 用户可感的问题（空输入、编号不存在）推带 note 的视图提示，而不是抛错变成一条 toast。
vantaloom.viewAction("todos", async (action, payload, ctx) => {
  const instance = (ctx && ctx.instance) || "default";

  if (action === "$init" || action === "$refresh") {
    pushView(instance);
    return;
  }

  if (action === "add") {
    const content = String((payload && payload.text) || "").trim();
    if (!content) {
      pushView(instance, "请输入待办内容后再点「添加」。");
      return;
    }
    const items = loadItems();
    items.push({ id: allocId(), text: content, done: false });
    saveItems(items);
    pushView(instance);
    return;
  }

  if (action === "apply") {
    // 表单值一律是字符串（Record<string,string>），按字符串比较编号。
    const wanted = String((payload && payload.id) || "").trim();
    const op = String((payload && payload.op) || "完成").trim();
    if (!wanted) {
      pushView(instance, "请填写要操作的条目编号。");
      return;
    }
    const items = loadItems();
    let found = false;
    const next = [];
    for (let i = 0; i < items.length; i++) {
      const item = items[i];
      if (String(item.id) !== wanted) {
        next.push(item);
        continue;
      }
      found = true;
      if (op === "删除") continue;
      next.push({ id: item.id, text: item.text, done: op !== "撤销" });
    }
    if (!found) {
      pushView(instance, "编号 " + wanted + " 不存在，可能已被删除。");
      return;
    }
    saveItems(next);
    pushView(instance);
    return;
  }

  if (action === "clear-done") {
    const items = loadItems();
    const next = [];
    for (let i = 0; i < items.length; i++) {
      if (!items[i].done) next.push(items[i]);
    }
    saveItems(next);
    pushView(instance, next.length === items.length ? "没有已完成的条目可清除。" : "");
    return;
  }

  // 清单 views[].actions 之外的动作在服务端就被拒了，走到这里只可能是新增了
  // 动作却忘了实现——如实记一条日志。
  vantaloom.log("warn", "未处理的视图动作: " + action);
});
