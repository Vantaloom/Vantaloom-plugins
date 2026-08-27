// 节制模式（lean-mode）—— 抑制大模型的过度防御性编程与低效验证循环。
//
// **零权限插件**：没有 files / commands / api / network / model 任何一项。它读不到
// 你的代码，也跑不了命令。它唯一能做的事就是**在正确的时刻说正确的一句话**，
// 用的是宿主给插件的三条「不被调用也能说话」的缝：
//
//   ① 每轮上下文块（contextBlock）—— 一份贴在动态上下文末端的守则，每一轮都在。
//   ② 工具尾注（toolNote）—— 命令失败/命令过多/同一文件反复改时，当场追一行。
//   ③ 工具（lean_review）+ 预设 + 斜杠命令 —— 让「值不值得写」变成一次显式裁决。
//
// ⚠️ 三条硬约束，改之前先读：
//
//  1. **contextBlock 必须幂等。** 同样的状态必须返回同样的字符串。往里塞计数器、
//     时间戳、耗时统计 = 每轮内容都不同 = 亲手关掉整台机器的提示词缓存。所以本
//     文件里 contextBlock 只从 vantaloom.config() 派生，一个计数器都不碰；计数器
//     全部留在 toolNote 那一侧（尾注没有幂等要求）。
//  2. **尾注会随工具结果永久落盘**，且单条 ≤512 字节、每次运行 ≤40 条。所以每一
//     类提醒在一轮里**最多响一次**，靠 runId 换代清空。宁可少说也不要刷屏——一条
//     被无视的重复提醒比不说更糟。
//  3. **上下文块的 1500 字节预算是所有插件合用的。** 本插件把自己压在 ~700 字节
//     以内，剩下的留给别人（超出会被响亮截断，谁都不好看）。
//
// goja 语法面：ES5 var/function，无可选链 `?.`、无 `??`、无 timers、无 require。
"use strict";

// ── 配置 ────────────────────────────────────────────────────────────────────

// 用户配置（插件页 JSON 编辑，或「节制工程师」预设创建会话时选的那两项）：
//
//   buildProfile   构建系统：gradle | maven | go | node | cargo | python | 其它
//   strictness     严格程度："标准" | "严格"
//   testCommand    本工程「只跑受影响用例」的真实命令（填了就直接进上下文块）
//   buildCommand   本工程「只编译不测试」的真实命令
//   shellNudgeAt   一轮里第几条命令时提醒复用 daemon（默认 8，0 = 关掉）
//   editThrashAt   同一个文件一轮改到第几次时提醒根因没找到（默认 4，0 = 关掉）
//   extraRules     追加到守则末尾的一行自定义规则（≤90 字节，会占用字节预算）
function cfg() {
  var c;
  try {
    c = vantaloom.config() || {};
  } catch (e) {
    c = {};
  }
  return c;
}

function cfgString(c, key, fallback) {
  var v = c[key];
  if (typeof v === "string") {
    v = v.replace(/^\s+|\s+$/g, "");
    if (v) {
      return v;
    }
  }
  return fallback;
}

function cfgNumber(c, key, fallback) {
  var v = c[key];
  if (typeof v === "number" && isFinite(v) && v >= 0) {
    return Math.floor(v);
  }
  return fallback;
}

// ── 构建配方表 ──────────────────────────────────────────────────────────────
//
// 每个 profile 三件事：怎么保住常驻进程、怎么只跑受影响的用例、哪些开关会把一轮
// 拖成十分钟。命令是**模板**，用户在配置里填了真实命令就以真实的为准。

var PROFILES = {
  gradle: {
    label: "Gradle",
    build: "./gradlew :<模块>:compileJava",
    test: "./gradlew :<模块>:test --tests <完整类名>",
    banned: "--no-daemon / clean / --rerun-tasks",
    why: "daemon 冷启动 + 全量配置阶段，每次几十秒到几分钟；clean 还会丢掉全部增量产物",
  },
  maven: {
    label: "Maven",
    build: "mvn -o -q -DskipTests compile",
    test: "mvn -o -q -Dtest=<类名>#<方法名> test",
    banned: "clean / -U（强制刷新依赖）/ 无 -o 的联网解析",
    why: "clean 丢掉 target/、-U 每次都去远程仓库对账",
  },
  go: {
    label: "Go",
    build: "go build ./<包>/...",
    test: "go test ./<包>/ -run '^TestXxx$' -count=1",
    banned: "go clean -cache / -count=0 之外的全量 ./... 反复跑",
    why: "清掉构建缓存后每次都是冷编译",
  },
  node: {
    label: "Node",
    build: "npx tsc --noEmit -p <tsconfig>",
    test: "npx vitest run <文件> -t '<用例名>'",
    banned: "删 node_modules 重装 / 每次都跑全量 e2e",
    why: "重装依赖是分钟级操作，绝大多数问题与它无关",
  },
  cargo: {
    label: "Cargo",
    build: "cargo check -p <crate>",
    test: "cargo test -p <crate> <用例名> -- --nocapture",
    banned: "cargo clean / 无谓的 --release",
    why: "clean 丢掉全部增量编译产物；release 构建慢一个数量级",
  },
  python: {
    label: "Python",
    build: "python -m compileall -q <包>",
    test: "pytest <文件>::<用例> -x -q",
    banned: "反复重建 venv / 每次跑全量 pytest",
    why: "重建虚拟环境是分钟级操作",
  },
};

function profileOf(c) {
  var name = cfgString(c, "buildProfile", "gradle");
  var p = PROFILES[name];
  if (p) {
    return p;
  }
  return {
    label: name,
    build: "（只编译不跑测试的那条命令）",
    test: "（只跑受影响用例的那条命令）",
    banned: "任何会丢掉缓存或重建环境的开关",
    why: "冷启动与全量重建是一轮耗时的主要来源",
  };
}

// ── ① 每轮上下文块 ──────────────────────────────────────────────────────────
//
// 这是本插件最主要的施压面：模型可以忘掉一条系统提示，但忘不掉每一轮都贴在动态
// 上下文末端的东西。所以它必须**短**（别人还要用这 1500 字节）、**具体**（「写得
// 简洁些」没有任何约束力，「私有方法不再校验」有）、**幂等**（见文件头）。

// CONTEXT_BLOCK_BUDGET 是本插件给自己定的字节上限。宿主那 1500 字节是**所有**贡献者
// 合用的，按人数平分后超出的部分会被响亮截断；与其被从中间切一刀切出半句话，不如
// 自己决定丢哪一条。
var CONTEXT_BLOCK_BUDGET = 880;

// utf8Len 按 UTF-8 字节数算——宿主的预算单位是字节不是字符，一个汉字占 3 字节，
// 用 .length 会低估三倍。
function utf8Len(s) {
  var bytes = 0;
  for (var i = 0; i < s.length; i++) {
    var code = s.charCodeAt(i);
    if (code < 0x80) {
      bytes += 1;
    } else if (code < 0x800) {
      bytes += 2;
    } else if (code >= 0xd800 && code <= 0xdbff) {
      bytes += 4;
      i++;
    } else {
      bytes += 3;
    }
  }
  return bytes;
}

// clip 按**字节**截断（不是字符）。按字符截会低估三倍：60 个汉字是 180 字节，足以
// 让核心守则自己就撑爆预算，可选行丢光了也救不回来。
function clip(s, maxBytes) {
  if (typeof s !== "string" || utf8Len(s) <= maxBytes) {
    return s;
  }
  var bytes = 0;
  for (var i = 0; i < s.length; i++) {
    var step = utf8Len(s.charAt(i));
    if (bytes + step > maxBytes - 3) {
      return s.slice(0, i) + "…";
    }
    bytes += step;
  }
  return s;
}

function buildContextBlock() {
  var c = cfg();
  var strict = cfgString(c, "strictness", "标准") === "严格";
  var lines = [];

  lines.push("· 校验只在信任边界做一次（公开 API / 命令入口 / 外部输入）；私有方法与同模块调用不校验。");
  lines.push("· catch 后 return null/false/empty = 盖住根因；失败不是正常业务路径就让它抛。");
  lines.push("· 只有一个实现的接口、只有一个调用点的工厂/策略，不写。");
  lines.push("· 修 bug 先改根因；加兜底 = 没找到根因，必须兜底就注明谁家的问题、何时可删。");
  lines.push("· 新增 >50 行先报：预计 N 行 / 其中 M 行是校验兜底 / 不写的代价。拿不准调 lean_review。");

  // 用户填的命令长度不可控，先各自截到 72 字节再拼——上下文块的预算是所有插件
  // 合用的，不能因为某人的命令特别长就把别人挤掉。
  var testCommand = clip(cfgString(c, "testCommand", ""), 72);
  var buildCommand = clip(cfgString(c, "buildCommand", ""), 72);
  var p = profileOf(c);
  if (testCommand || buildCommand) {
    lines.push(
      "· 验证回路：" +
        (buildCommand ? "先 `" + buildCommand + "`，" : "先编译，") +
        (testCommand ? "再 `" + testCommand + "`" : "再只跑受影响的用例") +
        "。全量一轮一次，放最后。"
    );
  } else {
    lines.push(
      "· " + p.label + "：保住常驻进程，禁 " + p.banned + "；先编译再测试，只跑受影响的用例，全量一轮一次。"
    );
  }

  // 上面几条是核心守则，一条都不能少。下面两条是可选的——**由本插件自己决定丢哪
  // 条**，而不是等宿主按字节数从中间一刀切下去（那会切出半句话）。
  var optional = [];
  if (strict) {
    optional.push("· 【严格】交付前说清改了几行、删了几行；新增多于删除要给理由。");
  }
  var extra = cfgString(c, "extraRules", "");
  if (extra) {
    optional.push("· " + clip(extra, 90));
  }

  var text = "【节制守则 · 每轮生效】\n" + lines.join("\n");
  for (var i = 0; i < optional.length; i++) {
    var candidate = text + "\n" + optional[i];
    if (utf8Len(candidate) <= CONTEXT_BLOCK_BUDGET) {
      text = candidate;
    }
  }
  return text;
}

vantaloom.contextBlock(function () {
  // req 里只有 {conversationId, reason}，两者都不参与——本块的内容只由用户配置
  // 决定，这正是它幂等的原因。
  return buildContextBlock();
});

// ── ② 工具尾注 ──────────────────────────────────────────────────────────────
//
// 三类提醒，每类一轮最多响一次（第三类是每个文件一次）。runId 一变就整代清空，
// 所以内存占用是 O(本轮碰过的文件数)。

var runState = { runId: "", shellCount: 0, saidFailure: false, saidBudget: false, thrash: {}, saidThrash: {} };

function ensureRun(runId) {
  var id = typeof runId === "string" ? runId : "";
  if (runState.runId !== id) {
    runState = { runId: id, shellCount: 0, saidFailure: false, saidBudget: false, thrash: {}, saidThrash: {} };
  }
}

function shortPath(p) {
  if (typeof p !== "string" || !p) {
    return "";
  }
  var parts = p.split(/[\\/]/);
  return parts[parts.length - 1] || p;
}

vantaloom.toolNote(function (req) {
  // req = {conversationId, runId, tool, paths, ok}
  // ⚠️ 这里**拿不到命令正文，也拿不到结果正文**（宿主刻意不给），所以下面所有判断
  // 都只用得上「哪个工具、成没成、碰了哪些路径」这三样。别指望在这里解析命令行。
  if (!req) {
    return "";
  }
  ensureRun(req.runId);
  var c = cfg();

  if (req.tool === "vantaloom_shell") {
    runState.shellCount += 1;

    // 失败的那一刻，正是「加个 try/catch 让它过去」最有诱惑力的时刻。
    if (!req.ok && !runState.saidFailure) {
      runState.saidFailure = true;
      return (
        "【节制】命令失败了。先把根因定位到具体那一行再改代码——" +
        "加 try/catch、加默认值、放宽校验把它盖过去，会让之后每一次编辑都更贵。" +
        "如果失败信息不够，去拿更多信息，不要去猜。"
      );
    }

    var nudgeAt = cfgNumber(c, "shellNudgeAt", 8);
    if (nudgeAt > 0 && !runState.saidBudget && runState.shellCount >= nudgeAt) {
      runState.saidBudget = true;
      var p = profileOf(c);
      return (
        "【节制】本轮已经跑了 " + runState.shellCount + " 条命令。" +
        "构建/测试请复用常驻进程（" + p.label + "：禁用 " + p.banned + "），" +
        "只跑受影响的那几个用例，全量验证一轮最多一次、放在最后。"
      );
    }
    return "";
  }

  if (req.tool === "vantaloom_edit") {
    var thrashAt = cfgNumber(c, "editThrashAt", 4);
    if (thrashAt <= 0 || !req.paths || !req.paths.length) {
      return "";
    }
    for (var i = 0; i < req.paths.length; i++) {
      var key = req.paths[i];
      if (typeof key !== "string" || !key) {
        continue;
      }
      runState.thrash[key] = (runState.thrash[key] || 0) + 1;
      if (runState.thrash[key] >= thrashAt && !runState.saidThrash[key]) {
        runState.saidThrash[key] = true;
        return (
          "【节制】" + shortPath(key) + " 本轮已经改了 " + runState.thrash[key] + " 次。" +
          "反复微调同一处通常意味着根因还没定位到——停下来把完整调用路径读一遍，" +
          "而不是再加一层保护。"
        );
      }
    }
  }

  return "";
});

// ── ③ lean_review：把「值不值得写」变成一次显式裁决 ─────────────────────────
//
// 它不读代码，只对模型**自己描述**的东西做裁决——所以它的价值不在于「审查」，而在
// 于**强迫把打算做的事说出来**（跟计划工具是同一个机制），以及把说出来的东西撞上
// 一张不会让步的规则表。规则是确定性的：同样的输入永远同样的裁决。

var RULES = [
  {
    id: "internal-guard",
    when: function (a) {
      return (a.kind === "null-check" || a.kind === "argument-validation") && a.callers === "internal";
    },
    verdict: "drop",
    why: "校验只在信任边界做一次。这个方法的调用方全在同模块内部，参数在进入模块时已经校验过了。",
    instead: "删掉这条校验。真的担心传错，就用类型表达（不可空类型 / 值对象 / 构造期校验），别用运行时检查。",
  },
  {
    id: "unproven-safety",
    when: function (a) {
      return a.kind === "safety-subsystem" && a.failureSeen !== "yes";
    },
    verdict: "drop",
    why: "超时/重试/熔断/追踪/租约这类子系统的成本是永久的，而你还没见过它要防的那次失败。",
    instead: "先让失败真实发生一次（或找到它发生过的日志），再决定要不要写。现在只把失败原样抛出去。",
  },
  {
    id: "swallowing-catch",
    when: function (a) {
      return a.kind === "try-catch" && a.failureSeen !== "yes";
    },
    verdict: "rewrite",
    why: "捕获一个你还没见过的异常，几乎一定会写成「记一条日志然后继续」——那会把清晰的崩溃换成很难查的错误值。",
    instead: "不要 catch。让它抛到能真正处理它的那一层（命令入口 / 事件回调 / 请求边界），在那里一次性转成用户看得懂的话。",
  },
  {
    id: "single-impl-abstraction",
    when: function (a) {
      return a.kind === "abstraction";
    },
    verdict: "rewrite",
    why: "接口/工厂/策略/Builder 只有在**已经有**第二个实现时才有意义。为「将来可能要换」而抽的缝，将来八成不在那个位置。",
    instead: "先写具体实现。真出现第二个实现时再抽——那时你才知道该沿哪条缝抽，而且改起来比现在便宜。",
  },
  {
    id: "fallback-without-root-cause",
    when: function (a) {
      return a.kind === "fallback";
    },
    verdict: "drop",
    why: "兜底会把根因永久藏起来，而根因还在，只是换个地方以更难查的形式出现。",
    instead: "回去定位根因。确实改不动（根因在第三方代码里）才写兜底，并且必须注明：是谁家的问题、什么条件下这段可以删。",
  },
  {
    id: "oversized-change",
    when: function (a) {
      return a.addedLines >= 200;
    },
    verdict: "rewrite",
    why: "新增 " + "≥200 行" + " 已经不是修改而是重写。重写会把现有行为的每一个隐含约定重新赌一次。",
    instead: "拆成能独立验证的小步；或者先说清楚为什么必须一次性这么大，让用户决定。",
  },
  {
    id: "no-alternative-stated",
    when: function (a) {
      return !a.alternative && a.kind !== "test";
    },
    verdict: "rewrite",
    why: "说不出「不写它会怎样」，说明还没想清楚它在防什么。",
    instead: "先用一句话写出不写它的后果。写不出来 = 它防的是想象中的失败 = 不要写。",
  },
  {
    id: "defensive-copy-internal",
    when: function (a) {
      return a.kind === "defensive-copy" && a.callers === "internal";
    },
    verdict: "drop",
    why: "对模块内部的调用方做防御性拷贝，是在防自己写的代码；成本是每次调用的分配开销和一堆看不出意图的样板。",
    instead: "删掉。跨模块边界返回集合时才需要不可变包装，内部直接传。",
  },
  {
    id: "unknown-callers",
    when: function (a) {
      return a.callers === "unknown";
    },
    verdict: "rewrite",
    why: "还没查清楚谁在调用它，就无法判断这里是不是信任边界——这时任何决定都是猜的。",
    instead: "先查调用方（找引用 / 全局搜符号），再回来做这个决定。这一步通常比写代码快得多。",
  },
];

vantaloom.tool("lean_review", function (args) {
  var input = args || {};
  var a = {
    kind: typeof input.kind === "string" ? input.kind : "other",
    description: typeof input.description === "string" ? input.description : "",
    addedLines: typeof input.addedLines === "number" && isFinite(input.addedLines) ? input.addedLines : 0,
    callers: typeof input.callers === "string" ? input.callers : "unknown",
    failureSeen: typeof input.failureSeen === "string" ? input.failureSeen : "unknown",
    alternative: typeof input.alternative === "string" ? input.alternative.replace(/^\s+|\s+$/g, "") : "",
  };

  var hits = [];
  for (var i = 0; i < RULES.length; i++) {
    if (RULES[i].when(a)) {
      hits.push({ rule: RULES[i].id, verdict: RULES[i].verdict, why: RULES[i].why, instead: RULES[i].instead });
    }
  }

  var verdict = "proceed";
  for (var j = 0; j < hits.length; j++) {
    if (hits[j].verdict === "drop") {
      verdict = "drop";
      break;
    }
    verdict = "rewrite";
  }

  var nextStep;
  if (verdict === "drop") {
    nextStep = "不要写它。按上面 instead 里的做法处理，然后直接继续手上的任务——不需要向用户请示，这是默认纪律。";
  } else if (verdict === "rewrite") {
    nextStep = "换成上面 instead 里的写法。改完之后如果新增行数比原计划少了一半以上，说明原来的方案确实过重。";
  } else {
    nextStep =
      "可以写。写的时候只写这一条路径需要的部分，不要顺手把相邻的地方也「加固」一遍；" +
      "写完报一句实际新增了多少行。";
  }

  return {
    verdict: verdict,
    subject: a.description,
    rules: hits,
    checked: {
      kind: a.kind,
      callers: a.callers,
      failureSeen: a.failureSeen,
      addedLines: a.addedLines,
      alternativeStated: a.alternative ? true : false,
    },
    nextStep: nextStep,
    note: "本裁决只基于你描述的内容，不读代码。规则是确定性的，同样的输入永远同样的结果。",
  };
});

// ── ④ 斜杠命令 ──────────────────────────────────────────────────────────────
//
// 命令的职责是**编排**：告诉 agent 接下来按什么步骤做。不在 handler 里做重活。

var FULL_DISCIPLINE =
  "从现在起按「节制守则」工作，直到我明确取消：\n\n" +
  "1. **校验只在信任边界做一次**——公开 API、命令入口、配置与外部系统的返回值、跨进程边界。" +
  "越过这条线的数据就是可信的：私有方法、同模块内部调用、构造期已校验过的字段，不再重复校验。\n" +
  "2. **不要用 catch 盖住根因**。`catch { return null/false/empty }` 或「记条日志继续走」" +
  "是把清晰的崩溃换成难查的错误值。只有当失败是一条正常业务路径时才捕获，否则让它抛。\n" +
  "3. **只有一个实现的抽象不写**。接口、工厂、策略、Builder、适配层——现在只有一个实现就直接写具体代码。\n" +
  "4. **修 bug 先改根因**。加兜底等于承认没找到根因；同一个问题修第三次时应该回去读完整调用路径，而不是加第三层保护。\n" +
  "5. **改动量与行为变化成比例**。新增 50 行以上先报一句：预计 N 行、其中 M 行是校验兜底、不写的代价是什么。\n" +
  "6. **写「安全代码」之前先回答三问**：这个失败真的发生过吗？发生了用户会怎样？不写它的代价是什么？" +
  "三问里有一问答不上就不要写——拿不准时调用 `lean_review` 工具。\n" +
  "7. **一轮的耗时是你的责任**：构建测试复用常驻进程、只跑受影响的用例、先编译再测试、全量验证一轮最多一次。\n" +
  "8. **可以说「不用改」**。如果最好的答案是删掉一段代码或者什么都不做，就直接这么说。\n\n" +
  "现在先不要动代码，用一两句话确认你理解了，然后等我的下一条指令。";

vantaloom.slashCommand("lean", function () {
  return {
    note: "节制模式已注入：校验只在边界、不用兜底盖根因、不写单实现抽象、改动量与行为变化成比例。",
    prompt: FULL_DISCIPLINE,
  };
});

vantaloom.slashCommand("lean_audit", function (req) {
  var scope = req && typeof req.args === "string" ? req.args.replace(/^\s+|\s+$/g, "") : "";
  var target = scope ? "范围限定在：" + scope + "。" : "范围是当前工程的主源码目录（不含测试）。";
  return {
    note: "节制审计：先量再删，产出可执行清单。",
    prompt:
      "做一次**过度防御性代码审计**。" + target + "\n\n" +
      "**第一步 · 量。** 用一次搜索（不要逐个文件读）统计下面几类的出现次数与密度（每千行多少条），" +
      "并列出密度最高的 5 个文件：\n" +
      "  a. 空值/参数校验（`Objects.requireNonNull`、`if (x == null) throw`、`Preconditions.*`、断言）\n" +
      "  b. 抛参数异常（`throw new IllegalArgumentException` 之类）\n" +
      "  c. catch 块里不重新抛出的（`return null` / `return false` / `return Optional.empty()` / 只记日志）\n" +
      "  d. 防御性拷贝与不可变包装（`List.copyOf`、`unmodifiable*`、构造里 `new ArrayList<>(...)`）\n" +
      "  e. 只有一个实现类的接口 / 只有一个调用点的工厂、策略、Builder\n\n" +
      "**第二步 · 判。** 对密度最高的那几个文件，逐条判定并归入三档：\n" +
      "  · **删**——调用方全在模块内部的校验、对内部调用方的防御性拷贝、防「还没发生过的失败」的设施；\n" +
      "  · **上移**——同一个校验在多层重复出现，只保留最外层那一次（写清保留哪一层、删掉哪几层）；\n" +
      "  · **留**——真正在信任边界上的，说明它守的是哪条边界。\n\n" +
      "**第三步 · 报。** 给一份表：文件 / 行号 / 现状 / 判定 / 预计减少行数。**先不要动手改**，" +
      "把表给我看，我挑哪些做。表末尾给一个总计：这次能删掉多少行、占主源码的百分之几。\n\n" +
      "注意：统计用搜索一次做完，不要为了数数把几十个文件整篇读进来——那本身就是一次昂贵的轮次。",
  };
});

vantaloom.slashCommand("lean_fast", function () {
  var c = cfg();
  var p = profileOf(c);
  var testCommand = cfgString(c, "testCommand", "");
  var buildCommand = cfgString(c, "buildCommand", "");
  return {
    note: p.label + " 提速回路已注入。",
    prompt:
      "从现在起把每一轮的验证成本压到最低，按下面这套回路走：\n\n" +
      "1. **先编译，不跑测试。** `" + (buildCommand || p.build) + "`。" +
      "编译错误用编译器查最快，用测试套件去查是把几十秒的事变成几分钟。\n" +
      "2. **只跑受影响的用例。** `" + (testCommand || p.test) + "`。" +
      "改了哪个类就跑哪个类的测试；不确定影响面就先查引用，别用全量测试代替思考。\n" +
      "3. **禁用这些开关：** " + p.banned + "。原因：" + p.why + "。\n" +
      "4. **全量测试一轮最多一次**，放在这一轮所有改动都完成之后，作为交付前的最后一次验证。\n" +
      "5. **一条命令跑到超时 = 命令选错了**，不是超时该调大。回去挑一个更小的目标。\n" +
      "6. **不要用哈希/校验和证明产物变了。** 构建输出和时间戳已经说明了，算一次 SHA256 不产生任何新信息。\n" +
      "7. **不要为了确认而重读刚写过的文件。** 编辑工具已经回了 diff；除非有具体理由怀疑写错了，否则直接往下走。\n\n" +
      "先用一句话确认这套回路，并告诉我这个工程里第 1、2 步的真实命令是什么" +
      "（我会把它填进插件配置的 buildCommand / testCommand，之后每一轮的上下文里都会带上）。",
  };
});
