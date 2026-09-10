// VTL 标签画廊示例插件 —— 全标签的活参考。
//
// 演示点：
//  - 一个视图分五页覆盖 packages/ui/src/components/vtl/tags.ts 里的**每一个标签**
//    （结构 / 文本 / 数据 / 反馈与折叠 / 媒体与图标 / 交互），写自己的视图时照抄语法即可；
//    它同时是「所有标签都真的渲染得出来」的人肉验收样本——少一个标签渲染不出来，
//    在这里一眼就能看见；
//  - 「换一组数据」是插件动作：同 (viewId, instance) 重推 = 同 EventID 原位刷新，
//    storage 记住当前数据集序号，跨会话保持；
//  - 表单把提交上来的 payload 原样回显——payload 就是表单里 `n:` 命名值收集成的
//    Record<string,string>，看一眼就明白它长什么样；
//  - 一个 `clk:` 指向**未声明动作**的按钮：前端渲染成禁用态（vtl-spec §5.1），
//    服务端也会拒绝派发。安全模型在这里是看得见的。
//  - $init：pane 空态自举时推出 storage 记忆的那组数据。
//
// 三组数据集共用同一段渲染代码——DSL 是拼出来的字符串，数据只管填充。

// —— VTL 文本小工具 ——
// 属性值一律加引号（未加引号的值不得含 `:` 与空格），引号内转义反斜杠与引号。
function q(value) {
  const text = value === undefined || value === null ? "" : String(value);
  return '"' + text.replace(/\\/g, "\\\\").replace(/"/g, '\\"') + '"';
}
// 正文里的字面 `[` `]` 要写 `\[` `\]`。
function t(value) {
  const text = value === undefined || value === null ? "" : String(value);
  return text.replace(/\[/g, "\\[").replace(/\]/g, "\\]");
}
// 原始块（md/code/katex/mermaid/diff）进入后只找自己的闭合标签：把内容里
// 可能提前闭合它的记号拆掉，否则视图会从中间截断。
function rawBlock(tag, value) {
  const text = value === undefined || value === null ? "" : String(value);
  return text.split("[/" + tag + "]").join("[ /" + tag + "]");
}

// 一张 96×48 的 data: 图（img 只接受 data: 与会话作用域句柄，外链一律拒绝）。
const DEMO_IMAGE =
  "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSI5NiIgaGVpZ2h0" +
  "PSI0OCIgdmlld0JveD0iMCAwIDk2IDQ4Ij48cmVjdCB3aWR0aD0iOTYiIGhlaWdodD0iNDgiIHJ4PSI2IiBmaWxsPSIjM2FhNmEwIi8+" +
  "PGNpcmNsZSBjeD0iMjgiIGN5PSIyNCIgcj0iMTIiIGZpbGw9IiNmZmZmZmYiIG9wYWNpdHk9Ii44NSIvPjxyZWN0IHg9IjQ4IiB5PSIx" +
  "NCIgd2lkdGg9IjM2IiBoZWlnaHQ9IjgiIHJ4PSI0IiBmaWxsPSIjZmZmZmZmIiBvcGFjaXR5PSIuNyIvPjxyZWN0IHg9IjQ4IiB5PSIy" +
  "OCIgd2lkdGg9IjIyIiBoZWlnaHQ9IjgiIHJ4PSI0IiBmaWxsPSIjZmZmZmZmIiBvcGFjaXR5PSIuNDUiLz48L3N2Zz4=";

const DATASETS = [
  {
    name: "A",
    desc: "构建流水线 —— 一次 CI 构建的概览数据",
    stats: [
      { label: "构建时长", value: "42s", sub: "较上次 -8s", tone: "accent" },
      { label: "通过用例", value: "128/130", sub: "2 个跳过", tone: "ok" },
      { label: "产物大小", value: "18.4 MB", sub: "win32-x64", tone: "muted" },
    ],
    progress: 82,
    progressText: "5/6 阶段",
    kv: [
      { key: "分支", value: "main" },
      { key: "提交", value: "5578018" },
      { key: "触发方式", value: "手动" },
    ],
    rows: [
      { name: "检出", value: "2s", note: "缓存命中" },
      { name: "编译", value: "31s", note: "增量" },
      { name: "测试", value: "9s", note: "128 通过" },
    ],
    chart: { type: "bar", cats: "检出,编译,测试,打包", vals: "2,31,9,4", unit: "s", title: "各阶段耗时" },
    trend: { cats: "-7,-6,-5,-4,-3,-2,-1,本次", vals: "63,55,58,47,52,44,50,42", unit: "s", title: "最近 8 次构建耗时" },
    pie: { cats: "编译,测试,打包,其他", vals: "31,9,4,2", title: "耗时占比" },
    notes: ["编译阶段占了七成时长", "测试全部通过，两个用例被跳过"],
  },
  {
    name: "B",
    desc: "网店周报 —— 一周销售概览数据",
    stats: [
      { label: "订单数", value: "1,284", sub: "环比 +12%", tone: "ok" },
      { label: "营收", value: "¥86,400", sub: "环比 +8%", tone: "accent" },
      { label: "退货率", value: "1.2%", sub: "环比 -0.3%", tone: "warn" },
    ],
    progress: 64,
    progressText: "月度目标 64%",
    kv: [
      { key: "统计周期", value: "07-07 至 07-13" },
      { key: "最佳品类", value: "数码配件" },
      { key: "新客占比", value: "37%" },
    ],
    rows: [
      { name: "桌面支架", value: "412 件", note: "销量第一" },
      { name: "扩展坞", value: "298 件", note: "缺货 2 天" },
      { name: "键帽套装", value: "187 件", note: "新品" },
    ],
    chart: { type: "bar", cats: "直播,搜索,推荐,其他", vals: "41,27,22,10", unit: "%", title: "各渠道营收占比" },
    trend: { cats: "周一,周二,周三,周四,周五,周六,周日", vals: "150,172,168,190,205,181,218", unit: "单", title: "本周每日订单数" },
    pie: { cats: "数码配件,家居,服饰", vals: "46,31,23", title: "品类占比" },
    notes: ["周日冲量明显，与直播场次重合", "扩展坞缺货两天，补货后回升"],
  },
  {
    name: "C",
    desc: "气象站 —— 一座观测站的实时读数",
    stats: [
      { label: "气温", value: "29.5°C", sub: "体感 33°C", tone: "warn" },
      { label: "湿度", value: "68%", sub: "偏高", tone: "accent" },
      { label: "气压", value: "1004 hPa", sub: "缓慢下降", tone: "muted" },
    ],
    progress: 45,
    progressText: "降水概率 45%",
    kv: [
      { key: "站点", value: "东郊 07 号站" },
      { key: "海拔", value: "43 m" },
      { key: "更新于", value: "10 分钟前" },
    ],
    rows: [
      { name: "08 时", value: "27.1°C", note: "东南风 2 级" },
      { name: "12 时", value: "31.4°C", note: "东南风 3 级" },
      { name: "16 时", value: "30.2°C", note: "雷阵雨" },
    ],
    chart: { type: "bar", cats: "今天,明天,后天", vals: "45,70,20", unit: "%", title: "未来三日降水概率" },
    trend: { cats: "03时,06时,09时,12时,15时,18时,21时,24时", vals: "24,23,25,27,29,31,30,28", unit: "°C", title: "今日逐 3 小时气温" },
    pie: { cats: "晴,多云,雷阵雨", vals: "40,35,25", title: "本月天况占比" },
    notes: ["气压缓慢下降，傍晚有雷阵雨", "湿度偏高，体感高于实测 3.5 度"],
  },
];

// ---------------------------------------------------------------------------
// 五页：结构与文本 / 数据 / 反馈与折叠 / 媒体与图标 / 交互
// 每个标签至少出现一次——tags.ts 是白名单真源，这里是它的活样本。
// ---------------------------------------------------------------------------

function structureTab(data) {
  const parts = [];
  parts.push("[tab tt:结构与文本]");
  parts.push("[h lv:1 结构标签]");
  parts.push("[p card 是分节容器（不是一张视觉卡片），row 横排、col 纵排、sec 是更轻的小节。]");
  parts.push("[row gap:lg]");
  parts.push("[col gap:sm]");
  parts.push("[small 这是一列，列间距用 gap 属性]");
  parts.push("[muted 弱化文字（muted）]");
  parts.push("[/col]");
  parts.push("[col]");
  parts.push("[small 第二列]");
  parts.push("[q by:" + q(data.name + " 数据集") + " " + t(data.desc) + "]");
  parts.push("[/col]");
  parts.push("[/row]");
  parts.push("[hr]");
  parts.push("[space sz:md]");
  parts.push("[sec tt:文本标签]");
  parts.push("[h lv:2 h：二级小标题]");
  parts.push("[h lv:3 h：三级小标题]");
  parts.push("[p p 是正文段落，排版与 assistant 正文一致——无壳内联。]");
  parts.push("[md]" + rawBlock("md", "md 原始块交给既有 markdown 渲染器：**加粗**、`行内代码`、\n\n- 列表一\n- 列表二") + "[/md]");
  parts.push("[code lang:js]" + rawBlock("code", "// code 原始块\nconst view = \"[card tt:标题][/card]\";") + "[/code]");
  parts.push("[katex blk]" + rawBlock("katex", "E = mc^2") + "[/katex]");
  parts.push("[/sec]");
  parts.push("[/tab]");
  return parts.join("\n");
}

function dataTab(data) {
  const parts = [];
  parts.push("[tab tt:数据]");
  parts.push("[row gap:md]");
  for (let i = 0; i < data.stats.length; i++) {
    const stat = data.stats[i];
    parts.push(
      "[stat l:" + q(stat.label) + " tx:" + q(stat.value) + " sub:" + q(stat.sub) + " v:" + q(stat.tone) + "]"
    );
  }
  parts.push("[/row]");
  parts.push("[row]");
  parts.push("[badge tx:accent v:accent][badge tx:ok v:ok][badge tx:warn v:warn][badge tx:err v:err][badge tx:muted v:muted]");
  parts.push("[/row]");
  for (let i = 0; i < data.kv.length; i++) {
    parts.push("[kv k:" + q(data.kv[i].key) + " tx:" + q(data.kv[i].value) + "]");
  }
  parts.push("[progress v:" + q(data.progress) + " l:进度 tx:" + q(data.progressText) + "]");
  parts.push("[table stripe]");
  parts.push("[tr hd][td 名称][td al:r 数值][td 备注][/tr]");
  for (let i = 0; i < data.rows.length; i++) {
    const row = data.rows[i];
    parts.push("[tr][td " + t(row.name) + "][td al:r " + t(row.value) + "][td " + t(row.note) + "][/tr]");
  }
  parts.push("[/table]");
  parts.push(
    "[chart typ:bar tt:" + q(data.chart.title) + " cats:" + q(data.chart.cats) +
    " vals:" + q(data.chart.vals) + " unit:" + q(data.chart.unit) + "]"
  );
  parts.push(
    "[chart typ:line tt:" + q(data.trend.title) + " cats:" + q(data.trend.cats) +
    " vals:" + q(data.trend.vals) + " unit:" + q(data.trend.unit) + "]"
  );
  parts.push(
    "[chart typ:donut tt:" + q(data.pie.title) + " cats:" + q(data.pie.cats) + " vals:" + q(data.pie.vals) + "]"
  );
  parts.push("[list]");
  for (let i = 0; i < data.notes.length; i++) {
    parts.push("[li " + t(data.notes[i]) + "]");
  }
  parts.push("[/list]");
  parts.push("[list ord start:1]");
  parts.push("[li 有序列表第一项]");
  parts.push("[li 有序列表第二项]");
  parts.push("[/list]");
  parts.push("[/tab]");
  return parts.join("\n");
}

function feedbackTab(data) {
  const parts = [];
  parts.push("[tab tt:反馈与折叠]");
  parts.push("[note v:info tt:info]");
  parts.push("[p note 有四档：info / ok / warn / err。]");
  parts.push("[/note]");
  parts.push("[note v:ok tt:ok][p 这一档表示成功。][/note]");
  parts.push("[note v:warn tt:warn][p 这一档表示需要注意。][/note]");
  parts.push("[note v:err tt:err][p 这一档表示失败。][/note]");
  parts.push("[empty tx:\"empty：空态占位，比一片空白诚实。\"]");
  parts.push("[det tt:\"折叠块（默认展开）\" open]");
  parts.push("[p det 的展开态由容器按 id 保管——虚拟列表里行滚出视口就被卸载，行内 state 活不过滚动。]");
  parts.push("[kv k:当前数据集 tx:" + q(data.name) + "]");
  parts.push("[/det]");
  parts.push("[det tt:另一个折叠块]");
  parts.push("[p 这一个默认收起（没写 open 标志）。]");
  parts.push("[/det]");
  parts.push("[/tab]");
  return parts.join("\n");
}

function mediaTab() {
  const parts = [];
  parts.push("[tab tt:媒体与图标]");
  parts.push("[sec tt:\"img：只接受 data: 与会话作用域句柄，外链一律拒绝\"]");
  parts.push("[img src:" + q(DEMO_IMAGE) + " alt:" + q("一张 data: 内联示例图") + " w:192]");
  parts.push("[/sec]");
  parts.push("[sec tt:\"icon：名字过白名单，未知名降级成中性圆点\"]");
  parts.push("[row]");
  const icons = ["check", "x", "info", "warn", "clock", "up", "down", "right", "chevron", "plus",
    "minus", "trendup", "trenddown", "file", "folder", "search", "terminal", "globe", "server",
    "database", "branch", "layers", "spark", "zap"];
  for (let i = 0; i < icons.length; i++) {
    parts.push("[icon n:" + q(icons[i]) + "]");
  }
  parts.push("[/row]");
  parts.push("[row]");
  parts.push("[icon n:spark v:accent][icon n:check v:ok][icon n:warn v:warn][icon n:x v:err][icon n:clock v:muted]");
  parts.push("[/row]");
  parts.push("[/sec]");
  parts.push("[sec tt:mermaid]");
  parts.push("[mermaid]" + rawBlock("mermaid", "graph LR\n  A[插件] --> B(vantaloom.view)\n  B --> C{VTL 渲染器}") + "[/mermaid]");
  parts.push("[/sec]");
  parts.push("[sec tt:diff]");
  parts.push("[diff lang:js]" + rawBlock("diff", "- vantaloom.card(\"weather\", data);\n+ vantaloom.view(\"weather\", dsl);") + "[/diff]");
  parts.push("[/sec]");
  parts.push("[/tab]");
  return parts.join("\n");
}

function interactiveTab(echo) {
  const parts = [];
  parts.push("[tab tt:交互]");
  parts.push("[p 交互标签只在插件视图里可用——agent 汇报的动作注册表默认为空，它画的东西只能显示。]");
  parts.push("[form sub:echo]");
  parts.push("[input n:name ph:\"文本输入（input）\" val:" + q(echo.name || "") + "]");
  parts.push("[ta n:memo ph:\"多行输入（ta）\" rows:3 val:" + q(echo.memo || "") + "]");
  parts.push("[sel n:level opts:\"低,中,高\" val:" + q(echo.level || "中") + "]");
  parts.push("[chk n:agree tx:\"勾选框（chk）\"" + (echo.agree ? " val" : "") + "]");
  parts.push("[row]");
  parts.push("[btn tx:提交 typ:submit v:primary]");
  parts.push("[btn tx:换一组数据 clk:shuffle]");
  parts.push("[btn tx:禁用态 dis]");
  parts.push("[/row]");
  parts.push("[/form]");
  // `clk:` 按钮只能带**一个**字符串参数，它经 arg 传，handler 里是 payload.arg。
  // 要多个字段就用表单（上面那个）。
  parts.push("[row]");
  parts.push("[btn tx:\"带 arg 的按钮\" clk:echo arg:\"我来自按钮的 arg\"]");
  parts.push("[muted 它触发的 payload 是 {arg: …}，在下面的回显表里看得到。]");
  parts.push("[/row]");
  parts.push("[row]");
  parts.push("[btn tx:\"未声明的动作\" clk:not-declared v:danger]");
  parts.push("[muted 左边这个按钮的动作不在清单 actions 里，所以渲染成禁用态；就算绕过前端，服务端也会拒绝派发。]");
  parts.push("[/row]");
  if (echo.submitted) {
    parts.push("[sec tt:\"上一次提交收到的 payload\"]");
    parts.push("[table]");
    parts.push("[tr hd][td 字段][td 值][/tr]");
    const keys = Object.keys(echo.submitted).sort();
    if (keys.length === 0) {
      parts.push("[tr][td （空对象）][td 无参按钮触发时就是这样][/tr]");
    }
    for (let i = 0; i < keys.length; i++) {
      parts.push("[tr][td " + t(keys[i]) + "][td " + t(echo.submitted[keys[i]]) + "][/tr]");
    }
    parts.push("[/table]");
    parts.push("[/sec]");
  }
  parts.push("[/tab]");
  return parts.join("\n");
}

function renderGallery(index, echo) {
  const data = DATASETS[index];
  const parts = [];
  parts.push("[card tt:VTL 标签画廊]");
  parts.push("[row]");
  parts.push("[badge tx:" + q("数据集 " + data.name + "（" + (index + 1) + "/" + DATASETS.length + "）") + " v:accent]");
  parts.push("[muted " + t(data.desc) + "]");
  parts.push("[/row]");
  parts.push("[tabs]");
  parts.push(structureTab(data));
  parts.push(dataTab(data));
  parts.push(feedbackTab(data));
  parts.push(mediaTab());
  parts.push(interactiveTab(echo || {}));
  parts.push("[/tabs]");
  parts.push("[/card]");
  return parts.join("\n");
}

// 归一化序号（负数/越界/非数都收敛到合法下标），推视图并记忆当前组。
function pushGallery(index, instance, echo) {
  const total = DATASETS.length;
  const i = ((Math.round(Number(index) || 0) % total) + total) % total;
  vantaloom.storage.set("setIndex", i);
  vantaloom.view("gallery", renderGallery(i, echo), {
    title: "VTL 标签画廊",
    instance: instance || "default",
  });
  return i;
}

vantaloom.tool("show_gallery", async () => {
  const saved = Number(vantaloom.storage.get("setIndex") || 0);
  try {
    const i = pushGallery(saved);
    return (
      "已在对话中展示 VTL 标签画廊（当前第 " + (i + 1) + "/" + DATASETS.length + " 组数据集）。" +
      "视图分「结构与文本 / 数据 / 反馈与折叠 / 媒体与图标 / 交互」五页展示全部标签，" +
      "点「换一组数据」可整个视图原位刷新。"
    );
  } catch (e) {
    // 事件权限被收回等情况：把原因如实还给模型，不抛裸错。
    return "展示画廊失败：" + String((e && e.message) || e);
  }
});

// 动作回路：shuffle（三组内置数据集轮换）/ echo（表单回显）/ $init 与 $refresh。
vantaloom.viewAction("gallery", async (action, payload, ctx) => {
  const instance = (ctx && ctx.instance) || "default";
  const saved = Number(vantaloom.storage.get("setIndex") || 0);

  if (action === "shuffle") {
    pushGallery(saved + 1, instance);
    return;
  }
  if (action === "echo") {
    const form = payload || {};
    pushGallery(saved, instance, {
      name: form.name,
      memo: form.memo,
      level: form.level,
      // 未勾选的 chk 根本不出现在表单数据里——这就是 Record<string,string> 的真实形态。
      agree: Object.prototype.hasOwnProperty.call(form, "agree"),
      submitted: form,
    });
    return;
  }
  if (action === "$init" || action === "$refresh") {
    pushGallery(saved, instance);
    return;
  }
  vantaloom.log("warn", "未处理的视图动作: " + action);
});
