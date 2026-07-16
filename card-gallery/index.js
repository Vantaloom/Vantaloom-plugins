// 卡片画廊示例插件 —— 声明式卡片全原语的活参考。
//
// 演示点：
//  - cards/gallery.json 用 Tabs 分四页覆盖全部 27 个白名单原语
//    （布局/文本/数据/反馈/交互/图像/图标），写自己的 spec 时照着抄语法即可；
//  - 宿主动作（host: toast / copy）由前端直接执行，不经插件、无需 handler，
//    且 args 可引用卡片本地 state（{{state.demoText}}）；
//  - 「换一组数据」是插件动作：同 (cardId, instance) 重推 = 同 EventID
//    原位刷新（数据推送式），storage 记住当前数据集序号，跨会话保持；
//  - $init：pane 空态自举时推出 storage 记忆的那组数据。
//
// 三组数据集共用同一份 spec —— 这正是声明式卡片的设计点：
// spec 是形状，数据只管填充。

const DATASETS = [
  {
    setName: "A",
    setDesc: "构建流水线 —— 一次 CI 构建的概览数据",
    metrics: [
      { label: "构建时长", value: "42s", hint: "较上次 -8s" },
      { label: "通过用例", value: "128/130", hint: "2 个跳过" },
      { label: "产物大小", value: "18.4 MB", hint: "win32-x64" },
    ],
    progress: 82,
    progressLabel: "Progress：流水线进度 82%",
    kv: [
      { key: "branch", label: "分支", value: "main" },
      { key: "commit", label: "提交", value: "5578018" },
      { key: "trigger", label: "触发方式", value: "手动" },
    ],
    rows: [
      { name: "检出", value: "2s", note: "缓存命中" },
      { name: "编译", value: "31s", note: "增量" },
      { name: "测试", value: "9s", note: "128 通过" },
    ],
    spark: [63, 55, 58, 47, 52, 44, 50, 42],
    sparkLabels: ["-7", "-6", "-5", "-4", "-3", "-2", "-1", "本次"],
    sparkLabel: "Sparkline：最近 8 次构建耗时（秒）",
    bars: [
      { label: "检出", value: 2 },
      { label: "编译", value: 31 },
      { label: "测试", value: 9 },
      { label: "打包", value: 4 },
    ],
    barsLabel: "BarChart：各阶段耗时（秒）",
  },
  {
    setName: "B",
    setDesc: "网店周报 —— 一周销售概览数据",
    metrics: [
      { label: "订单数", value: "1,284", hint: "环比 +12%" },
      { label: "营收", value: "¥86,400", hint: "环比 +8%" },
      { label: "退货率", value: "1.2%", hint: "环比 -0.3%" },
    ],
    progress: 64,
    progressLabel: "Progress：月度目标完成 64%",
    kv: [
      { key: "period", label: "统计周期", value: "07-07 至 07-13" },
      { key: "top", label: "最佳品类", value: "数码配件" },
      { key: "newRatio", label: "新客占比", value: "37%" },
    ],
    rows: [
      { name: "桌面支架", value: "412 件", note: "销量第一" },
      { name: "扩展坞", value: "298 件", note: "缺货 2 天" },
      { name: "键帽套装", value: "187 件", note: "新品" },
    ],
    spark: [150, 172, 168, 190, 205, 181, 218],
    sparkLabels: ["周一", "周二", "周三", "周四", "周五", "周六", "周日"],
    sparkLabel: "Sparkline：本周每日订单数",
    bars: [
      { label: "直播", value: 41 },
      { label: "搜索", value: 27 },
      { label: "推荐", value: 22 },
      { label: "其他", value: 10 },
    ],
    barsLabel: "BarChart：各渠道营收占比（%）",
  },
  {
    setName: "C",
    setDesc: "气象站 —— 一座观测站的实时读数",
    metrics: [
      { label: "气温", value: "29.5°C", hint: "体感 33°C" },
      { label: "湿度", value: "68%", hint: "偏高" },
      { label: "气压", value: "1004 hPa", hint: "缓慢下降" },
    ],
    progress: 45,
    progressLabel: "Progress：今日降水概率 45%",
    kv: [
      { key: "station", label: "站点", value: "东郊 07 号站" },
      { key: "altitude", label: "海拔", value: "43 m" },
      { key: "updated", label: "更新于", value: "10 分钟前" },
    ],
    rows: [
      { name: "08 时", value: "27.1°C", note: "东南风 2 级" },
      { name: "12 时", value: "31.4°C", note: "东南风 3 级" },
      { name: "16 时", value: "30.2°C", note: "雷阵雨" },
    ],
    spark: [24, 23, 25, 27, 29, 31, 30, 28],
    sparkLabels: ["03时", "06时", "09时", "12时", "15时", "18时", "21时", "24时"],
    sparkLabel: "Sparkline：今日逐 3 小时气温（°C）",
    bars: [
      { label: "今天", value: 45 },
      { label: "明天", value: 70 },
      { label: "后天", value: 20 },
    ],
    barsLabel: "BarChart：未来三日降水概率（%）",
  },
];

// 归一化序号（负数/越界/非数都收敛到合法下标），推卡并记忆当前组。
function pushGallery(index, instance) {
  const total = DATASETS.length;
  const i = ((Math.round(Number(index) || 0) % total) + total) % total;
  vantaloom.storage.set("setIndex", i);
  const data = Object.assign({}, DATASETS[i], { setIndex: i + 1 });
  vantaloom.card("gallery", data, {
    title: "卡片画廊",
    instance: instance || "default",
  });
  return i;
}

vantaloom.tool("show_gallery", async () => {
  const saved = Number(vantaloom.storage.get("setIndex") || 0);
  try {
    const i = pushGallery(saved);
    return (
      "已在对话中展示卡片画廊（当前第 " + (i + 1) + "/" + DATASETS.length + " 组数据集）。" +
      "卡片分「布局与文本 / 数据 / 反馈与图标 / 交互」四页展示全部原语，" +
      "点「换一组数据」可整卡原位刷新。"
    );
  } catch (e) {
    // 事件权限被收回等情况：把原因如实还给模型，不抛裸错。
    return "展示画廊失败：" + String((e && e.message) || e);
  }
});

// 卡片动作回路：shuffle（三组内置数据集轮换）/ $init（pane 空态自举）。
vantaloom.cardAction("gallery", async (actionId, args, ctx) => {
  const instance = (ctx && ctx.instance) || "default";
  const saved = Number(vantaloom.storage.get("setIndex") || 0);

  if (actionId === "shuffle") {
    pushGallery(saved + 1, instance);
    return;
  }
  if (actionId === "$init") {
    pushGallery(saved, instance);
    return;
  }
  vantaloom.log("warn", "未知卡片动作: " + actionId);
});
