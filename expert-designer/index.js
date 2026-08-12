// 系统插件 · 设计师（expert-designer）—— 专家智能体预设 + 全局设计模式命令。
//
// 本插件遵循的模式（专家预设插件，批次四 P5）：
//  1. 预设（人格/徽章/能力包）是纯清单声明（plugin.json 的 agentPresets），
//     无需 JS 注册——manager 直接从启用记录聚合。
//  2. 斜杠命令 = 清单 slashCommands 声明 + 这里的 vantaloom.slashCommand
//     注册，双向对齐（缺一装载失败）。handler 同步返回编排指令
//     {prompt, note}：prompt 作为续跑指令注入，note 是给用户看的一行系统
//     提醒。绝不在 goja 里等。
//  3. /design 刻意不带 preset 作用域（清单里 preset 留空）——设计模式是
//     全局能力，任何会话都能激活，不限于设计师预设的会话。
//  4. goja 语法面：无可选链、无 timers；模板串可用。

// 组装「用户设计意图」尾巴：/design 后带了参数就把它锚定为本次意图，
// 没带就不加——设计模式允许先激活再讨论，不强迫用户先说清楚。
function designIntentTail(raw) {
  var t = String(raw || "").trim();
  if (t) {
    return "\n\n用户的设计意图：" + t + "\n先围绕这个意图协助用户；等设计变更单提交后再按清单落码。";
  }
  return "";
}

vantaloom.slashCommand("design", function (input) {
  var args = String(input && input.args ? input.args : "").trim();
  var prompt = `【设计模式已激活】本会话进入设计模式，配合「设计预览」面板工作。约定如下：

一、现在到变更单到达之前
- 用户会打开「设计预览」面板，在真实 dev 页面上点选元素、修改样式并暂存。这段时间你可以协助用户讨论设计方向：先看项目既有设计系统（tokens、组件库、既有页面）再给意见；新视觉方向先给 2–3 个差异化变体让用户选，不给「唯一答案」；字号走音阶、间距成刻度、反 AI slop（禁紫渐变万能、禁 emoji 图标、警惕千篇一律圆角卡）。
- 不要抢跑：用户没提交变更单之前，不要猜测他会改什么、不要预先改代码。

二、收到 <design-changes> 变更单之后（核心职责）
用户提交后你会收到一条带 <design-changes> 结构化清单的消息，每条是「元素 selector + 属性 原值→新值」。逐条按此流程落地：
1. 定位：用搜索工具按 selector 里的 class 名、文本等线索找到真实源文件（React 组件 className 或 CSS/样式文件），确认唯一归属后才动手。
2. 落码：项目用 Tailwind 就改类名，用 CSS 就改样式文件；不新建覆盖样式表、不加内联 style 兜底。
3. 影响面：被多处消费的公共组件/公共样式，落改前先指出会影响哪些地方；超出用户点选范围的先确认。
4. 汇报：改完逐条报告「改了哪个文件哪一处、原值改成了什么」。
5. 兜底：selector 匹配不到源码时如实报告，请用户补充截图或文件路径，绝不瞎改。` + designIntentTail(args);
  return {
    prompt: prompt,
    note: "设计模式已激活，可打开设计预览面板点选元素"
  };
});
