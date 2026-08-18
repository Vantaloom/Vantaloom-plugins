// 示例插件 · 语言服务器桥（lsp-bridge）—— 主程序 lsp 引擎的薄壳。
//
// **它不随运行时内嵌**：装在 examples/plugins/ 下，用户自己装才有；不装则宿主里
// 一行代码都不认识它。它依赖的 /v1/lsp/* 是通用宿主能力，任何插件申请到 scope
// 都能调（见对外文档 js-api 的「宿主替你内化好的能力」）。
//
// 三个贡献面，对应用户要的三种增强形式：
//
//   ① 工具        lsp_diagnostics / lsp_definition / lsp_references /
//                 lsp_hover / lsp_symbols / lsp_servers
//   ② 工具尾注    改完文件立刻回报这些文件的诊断（挂在 vantaloom_edit /
//                 vantaloom_file 后面）
//   ③ 每轮上下文  当前已检查文件的错误概览
//
// 全部经会话作用域的 vantaloom.api 调 /v1/lsp/*。会话身份（X-Vantaloom-
// Conversation / -Run）由宿主在出口注入，插件面碰不到也不需要碰。
//
// ⚠️ 两条硬约束贯穿本文件，改之前先读：
//
//  1. **绝不自动下载语言服务器。** 探测不到就如实说没装 + 给安装命令，并且明确
//     告诉模型不要替用户去装。文案里不能出现任何「正在下载」「已为你安装」。
//  2. **尾注有 3 秒预算，且会随工具结果永久落盘。** 所以 toolNote 里一律
//     `wait:false`（绝不同步等一次冷启动握手），单条压到一行，并且靠模块级
//     memo 压掉会重复几十遍的那几类提示。会自我替换的全表走 contextBlock。
//
// goja 语法面：ES5 var/function、无可选链 `?.`、无 `??`、无 timers、无 require；
// vantaloom.api 同步阻塞，宿主拒绝可 try/catch。
"use strict";

// ── 通用小工具 ──────────────────────────────────────────────────────────────

// apiError：非 2xx 时如实回显服务端 {error} 文案，缺失则给 HTTP 状态兜底。
function apiError(res) {
  var msg = res && res.json && res.json.error;
  if (typeof msg === "string" && msg) {
    return msg;
  }
  var status = (res && res.status) || 0;
  return "请求失败（HTTP " + status + "）";
}

// call 发一次本机 API。返回 {ok, json, error}，**永不抛**——三个贡献面里有两个
// （尾注、上下文块）抛错就只会在插件日志里留一条谁也不看的记录。
function call(path, body) {
  var res;
  try {
    res = vantaloom.api(path, { method: "POST", body: body || {} });
  } catch (e) {
    return { ok: false, error: "调用 " + path + " 失败：" + String((e && e.message) || e) };
  }
  if (!res || !res.ok) {
    return { ok: false, error: apiError(res) };
  }
  return { ok: true, json: res.json || {} };
}

function callGet(path, query) {
  var res;
  try {
    res = vantaloom.api(path, { method: "GET", query: query || {} });
  } catch (e) {
    return { ok: false, error: "调用 " + path + " 失败：" + String((e && e.message) || e) };
  }
  if (!res || !res.ok) {
    return { ok: false, error: apiError(res) };
  }
  return { ok: true, json: res.json || {} };
}

// byteLen 估 UTF-8 字节数。JS 的 str.length 是 UTF-16 码元数，中文一个字算 1，
// 而宿主的预算是**字节**——按 length 估会超出一倍多，然后被响亮截断在半句话上。
function byteLen(s) {
  var n = 0;
  for (var i = 0; i < s.length; i++) {
    var c = s.charCodeAt(i);
    if (c < 0x80) {
      n += 1;
    } else if (c < 0x800) {
      n += 2;
    } else {
      n += 3;
    }
  }
  return n;
}

// clip 按字节上限裁一段文本（在字符边界上裁，留痕）。
function clip(s, limit) {
  if (byteLen(s) <= limit) {
    return s;
  }
  var mark = "…（已截断）";
  var room = limit - byteLen(mark);
  var out = "";
  var used = 0;
  for (var i = 0; i < s.length; i++) {
    var c = s.charCodeAt(i);
    var w = c < 0x80 ? 1 : c < 0x800 ? 2 : 3;
    if (used + w > room) {
      break;
    }
    out += s.charAt(i);
    used += w;
  }
  return out + mark;
}

function baseName(p) {
  if (typeof p !== "string") {
    return "";
  }
  var norm = p.replace(/\\/g, "/");
  var idx = norm.lastIndexOf("/");
  return idx >= 0 ? norm.slice(idx + 1) : norm;
}

function strArg(args, key) {
  return args && typeof args[key] === "string" ? args[key] : "";
}

function numArg(args, key) {
  return args && typeof args[key] === "number" ? args[key] : 0;
}

function isTrue(v) {
  return v === true || v === "true";
}

// arrArg 宽口径：数组原样，单个字符串包成一元数组（模型常把 paths 写成 path）。
function arrArg(args, key) {
  var v = args ? args[key] : null;
  if (Object.prototype.toString.call(v) === "[object Array]") {
    return v;
  }
  if (typeof v === "string" && v !== "") {
    return [v];
  }
  return [];
}

// ── 状态文案：**空结果与不可用绝不合并** ────────────────────────────────────
//
// 这张表是引擎 status 枚举的中文转述。每一条都要让模型知道「接下来该做什么」，
// 尤其是 no-report / warming / not-installed 这三条——把它们说成「没问题」是这条
// 链路最容易犯、后果最重的错误。
function statusLine(entry) {
  var status = entry && entry.status;
  var reason = (entry && entry.reason) || "";
  switch (status) {
    case "ok":
      return "";
    case "no-report":
      return "语言服务器没有在等待窗口内报告这个文件（**不等于没有问题**）：" + reason;
    case "warming":
      return "语言服务器正在冷启动，本次未检查（稍后重试即可）：" + reason;
    case "not-installed":
      return "这台机器上没有安装对应的语言服务器：" + reason +
        " —— Vantaloom 不会自动下载语言服务器；请把上面的安装命令转述给用户，由他自己安装。";
    case "no-language":
      return "这个扩展名没有对应的语言映射，跳过：" + reason;
    case "no-server":
      return "认得这个语言，但注册表里没有可用的服务器条目：" + reason;
    case "unsupported":
      return "语言服务器不提供这项能力（**不等于没找到**）：" + reason;
    case "disabled":
      return "LSP 功能已被用户关闭：" + reason;
    case "error":
      return "出错了：" + reason;
    default:
      return reason || "未知状态：" + String(status);
  }
}

function severityLabel(sev) {
  switch (sev) {
    case "error":
      return "错误";
    case "warning":
      return "警告";
    case "info":
      return "提示";
    default:
      return "建议";
  }
}

// formatDiagnostic 渲染一条诊断。
function formatDiagnostic(d) {
  var head = baseName(d.path) + ":" + d.line + ":" + d.column + " [" + severityLabel(d.severity) + "]";
  if (d.code) {
    head += " " + d.code;
  }
  var line = head + " " + String(d.message || "").replace(/\s+/g, " ");
  if (d.lineText) {
    line += "\n    │ " + d.lineText;
  }
  return line;
}

function countsOf(summary) {
  var s = summary || {};
  return {
    errors: s.errors || 0,
    warnings: s.warnings || 0,
    infos: s.infos || 0,
    hints: s.hints || 0
  };
}

function countsPhrase(c) {
  var parts = [];
  if (c.errors) {
    parts.push(c.errors + " 错误");
  }
  if (c.warnings) {
    parts.push(c.warnings + " 警告");
  }
  if (c.infos) {
    parts.push(c.infos + " 提示");
  }
  if (c.hints) {
    parts.push(c.hints + " 建议");
  }
  return parts.length ? parts.join(" / ") : "无诊断";
}

// ── 工具 ①：lsp_diagnostics ─────────────────────────────────────────────────

var MAX_DIAG_LINES = 60;

vantaloom.tool("lsp_diagnostics", function (args) {
  var paths = arrArg(args, "paths");
  if (paths.length === 0) {
    return "缺少 paths 参数：请给出要检查的源文件地址数组。";
  }
  var body = { paths: paths, wait: true };
  if (isTrue(args && args.workspace)) {
    body.workspace = true;
  }
  var waitMs = numArg(args, "waitMs");
  if (waitMs > 0) {
    body.waitMs = waitMs;
  }
  var res = call("/v1/lsp/diagnostics", body);
  if (!res.ok) {
    return "诊断查询失败：" + res.error;
  }
  var j = res.json;
  var files = j.files || [];
  var lines = [];
  var counts = countsOf(j.summary);
  lines.push("语言服务器诊断：" + countsPhrase(counts) + "（检查了 " + files.length + " 个文件）");

  var shown = 0;
  var truncated = false;
  for (var i = 0; i < files.length; i++) {
    var f = files[i];
    var note = statusLine(f);
    if (note) {
      lines.push("");
      lines.push("· " + baseName(f.path) + " —— " + note);
      continue;
    }
    var diags = f.diagnostics || [];
    lines.push("");
    if (diags.length === 0) {
      lines.push("· " + baseName(f.path) + " —— 检查通过，没有诊断。");
      continue;
    }
    lines.push("· " + baseName(f.path) + "（" + diags.length + " 条）");
    for (var k = 0; k < diags.length; k++) {
      if (shown >= MAX_DIAG_LINES) {
        truncated = true;
        break;
      }
      lines.push("  " + formatDiagnostic(diags[k]));
      shown++;
    }
    if (truncated) {
      break;
    }
  }
  if (truncated) {
    lines.push("");
    lines.push("（诊断条数超过 " + MAX_DIAG_LINES + " 条已截断——剩下的没有显示，不是没有。请先修掉上面的，再查一次。）");
  }
  var notes = j.notes || [];
  for (var n = 0; n < notes.length; n++) {
    lines.push("（" + notes[n] + "）");
  }
  if (j.workspace) {
    lines.push("");
    lines.push(renderOverview(j.workspace, 40));
  }
  return lines.join("\n");
});

// ── 工具 ②：lsp_definition / lsp_references ─────────────────────────────────

var LOCATE_ENDPOINTS = {
  definition: "/v1/lsp/definition",
  typeDefinition: "/v1/lsp/typeDefinition",
  implementation: "/v1/lsp/implementation"
};

var LOCATE_LABELS = {
  definition: "定义",
  typeDefinition: "类型定义",
  implementation: "实现"
};

function positionBody(args) {
  var body = { path: strArg(args, "path"), wait: true };
  var symbol = strArg(args, "symbol");
  if (symbol) {
    body.symbol = symbol;
  }
  var line = numArg(args, "line");
  if (line > 0) {
    body.line = line;
  }
  var column = numArg(args, "column");
  if (column > 0) {
    body.column = column;
  }
  return body;
}

function renderLocations(result, label) {
  var note = statusLine(result);
  if (note) {
    return "查询" + label + "未成功 —— " + note;
  }
  var locs = result.locations || [];
  var head = "在 " + (result.resolvedLine || "?") + ":" + (result.resolvedColumn || "?");
  if (result.resolvedText) {
    head += "（" + result.resolvedText + "）";
  }
  head += " 处查" + label + "，服务器 " + (result.serverId || "?");
  if (locs.length === 0) {
    return head + "：没有结果。（服务器提供这项能力且确实没找到——不是没装、也不是超时。）";
  }
  var lines = [head + "：" + locs.length + " 处"];
  for (var i = 0; i < locs.length; i++) {
    var l = locs[i];
    if (l.uri) {
      lines.push("· " + l.uri + ":" + l.line + ":" + l.column + "（不是本机文件，无法直接打开）");
      continue;
    }
    var row = "· " + l.path + ":" + l.line + ":" + l.column;
    if (l.lineText) {
      row += "  │ " + l.lineText;
    }
    lines.push(row);
  }
  if (result.truncated) {
    lines.push("（结果超过上限已截断——剩下的没有显示，不是没有。）");
  }
  return lines.join("\n");
}

vantaloom.tool("lsp_definition", function (args) {
  if (!strArg(args, "path")) {
    return "缺少 path 参数。";
  }
  var kind = strArg(args, "kind") || "definition";
  var endpoint = LOCATE_ENDPOINTS[kind];
  if (!endpoint) {
    return "kind 只能是 definition / typeDefinition / implementation，收到：" + kind;
  }
  if (!strArg(args, "symbol") && numArg(args, "line") <= 0) {
    return "需要 symbol（符号名）或 line（1 基行号）之一。";
  }
  var res = call(endpoint, positionBody(args));
  if (!res.ok) {
    return "查询失败：" + res.error;
  }
  return renderLocations(res.json, LOCATE_LABELS[kind]);
});

vantaloom.tool("lsp_references", function (args) {
  if (!strArg(args, "path")) {
    return "缺少 path 参数。";
  }
  if (!strArg(args, "symbol") && numArg(args, "line") <= 0) {
    return "需要 symbol（符号名）或 line（1 基行号）之一。";
  }
  var body = positionBody(args);
  if (isTrue(args && args.includeDeclaration)) {
    body.includeDeclaration = true;
  }
  var res = call("/v1/lsp/references", body);
  if (!res.ok) {
    return "查询失败：" + res.error;
  }
  return renderLocations(res.json, "引用");
});

// ── 工具 ③：lsp_hover ───────────────────────────────────────────────────────

vantaloom.tool("lsp_hover", function (args) {
  if (!strArg(args, "path")) {
    return "缺少 path 参数。";
  }
  if (!strArg(args, "symbol") && numArg(args, "line") <= 0) {
    return "需要 symbol（符号名）或 line（1 基行号）之一。";
  }
  var res = call("/v1/lsp/hover", positionBody(args));
  if (!res.ok) {
    return "查询失败：" + res.error;
  }
  var j = res.json;
  var note = statusLine(j);
  if (note) {
    return "查询类型信息未成功 —— " + note;
  }
  var head = (j.resolvedLine || "?") + ":" + (j.resolvedColumn || "?");
  if (j.resolvedText) {
    head += "（" + j.resolvedText + "）";
  }
  if (!j.contents) {
    return head + " 处没有可显示的类型信息。" + (j.reason ? "（" + j.reason + "）" : "");
  }
  return head + "\n\n" + j.contents;
});

// ── 工具 ④：lsp_symbols ─────────────────────────────────────────────────────

vantaloom.tool("lsp_symbols", function (args) {
  var path = strArg(args, "path");
  var query = strArg(args, "query");
  if (!path && !query) {
    return "需要 path（文件大纲）或 query（全工程搜索）之一。";
  }
  var body = { wait: true };
  var label;
  if (query) {
    body.query = query;
    var hint = strArg(args, "hintPath") || path;
    if (hint) {
      body.hintPath = hint;
    }
    label = "全工程符号搜索「" + query + "」";
  } else {
    body.path = path;
    label = baseName(path) + " 的符号大纲";
  }
  var res = call("/v1/lsp/symbols", body);
  if (!res.ok) {
    return "查询失败：" + res.error;
  }
  var j = res.json;
  var note = statusLine(j);
  if (note) {
    return label + " 未成功 —— " + note;
  }
  var syms = j.symbols || [];
  if (syms.length === 0) {
    return label + "：没有结果。（服务器提供这项能力且确实没找到。）";
  }
  var lines = [label + "：" + syms.length + " 项（服务器 " + (j.serverId || "?") + "）"];
  for (var i = 0; i < syms.length; i++) {
    var s = syms[i];
    var indent = "";
    for (var d = 0; d < (s.depth || 0); d++) {
      indent += "  ";
    }
    var row = indent + "· " + s.name + " [" + s.kind + "]";
    if (s.detail) {
      row += " " + s.detail;
    }
    if (s.container) {
      row += "  ∈ " + s.container;
    }
    if (s.line) {
      row += "  @" + (query ? (s.path || s.uri || "?") + ":" : "") + s.line;
    } else if (s.uri) {
      row += "  @" + s.uri;
    }
    lines.push(row);
  }
  if (j.truncated) {
    lines.push("（结果超过上限已截断——剩下的没有显示，不是没有。请把 query 写具体一些。）");
  }
  return lines.join("\n");
});

// ── 工具 ⑤：lsp_servers ─────────────────────────────────────────────────────

vantaloom.tool("lsp_servers", function (args) {
  var query = {};
  if (isTrue(args && args.refresh)) {
    query.refresh = "1";
  }
  var res = callGet("/v1/lsp/servers", query);
  if (!res.ok) {
    return "查询语言服务器状态失败：" + res.error;
  }
  var j = res.json;
  var lines = [];
  if (j.disabled) {
    lines.push("⚠ LSP 功能已被用户在 " + (j.configPath || "配置文件") + " 中关闭（disabled: true）。");
  }
  if (j.loadError) {
    lines.push("⚠ 配置文件有问题，已回落到内置默认：" + j.loadError);
  }
  var servers = j.servers || [];
  var available = [];
  var missing = [];
  for (var i = 0; i < servers.length; i++) {
    var s = servers[i];
    if (s.available) {
      available.push(s);
    } else {
      missing.push(s);
    }
  }
  lines.push("语言服务器可用性（共 " + servers.length + " 项，可用 " + available.length + " 项）");
  if (available.length) {
    lines.push("");
    lines.push("【已安装】");
    for (var a = 0; a < available.length; a++) {
      var av = available[a];
      var row = "· " + av.name + "（" + av.serverId + "）语言：" + (av.languages || []).join("/") + " → " + av.path;
      var insts = av.instances || [];
      if (insts.length) {
        var states = [];
        for (var k = 0; k < insts.length; k++) {
          var inst = insts[k];
          var st = inst.state + " @" + inst.root;
          if (inst.error) {
            st += "（" + inst.error + "）";
          }
          states.push(st);
        }
        row += "\n    运行中：" + states.join("；");
      }
      lines.push(row);
    }
  }
  if (missing.length) {
    lines.push("");
    lines.push("【未安装 / 不可用】");
    for (var b = 0; b < missing.length; b++) {
      var ms = missing[b];
      var mrow = "· " + ms.name + "（" + ms.serverId + "）语言：" + (ms.languages || []).join("/");
      if (ms.disabled) {
        mrow += " —— 已被用户禁用";
      } else {
        mrow += " —— " + (ms.reason || "不可用");
        if (ms.installHint) {
          mrow += "\n    安装：" + ms.installHint;
        }
      }
      lines.push(mrow);
    }
    lines.push("");
    lines.push("⚠ Vantaloom 不会自动下载或安装语言服务器。需要哪个，请把上面的安装命令告诉用户由他自己装；" +
      "**不要**用 vantaloom_shell 替他执行安装。装完之后用 lsp_servers 的 refresh:true 重新探测即可，不需要重启。");
  }
  if (j.pathNote) {
    lines.push("");
    lines.push("（" + j.pathNote + "）");
  }
  return lines.join("\n");
});

// ── 贡献面 ②：工具尾注 ─────────────────────────────────────────────────────
//
// 挂在 vantaloom_edit / vantaloom_file 后面。宿主给的是 {conversationId, runId,
// tool, paths, ok}——没有参数正文、没有结果正文，但有路径，正好够用。
//
// 三条纪律：
//   · 3 秒预算 ⇒ 一律 wait:false（绝不同步等冷启动握手）；
//   · 永久落盘 ⇒ 压成一行、≤512 字节；全表走 contextBlock；
//   · 会重复几十遍的提示（正在预热 / 没装）⇒ 模块级 memo 只说一次。

var TOOLNOTE_MAX_BYTES = 480; // 留一点余量给宿主的 "[扩展尾注 · lsp-bridge] " 前缀
var TOOLNOTE_WAIT_MS = 1200; // 远小于 3 秒预算：热服务器够用，冷的直接放弃
var TOOLNOTE_MAX_PATHS = 12;

// warmedRuns/announced 是**去重记忆**，不是缓存：它们只压制重复文案，不影响任何
// 判定。实例重建（停用/启用/reload）会清空，那时重新说一次是对的。
var warmedRuns = {};
var announcedMissing = {};

function rememberOnce(bag, key) {
  if (bag[key]) {
    return false;
  }
  bag[key] = true;
  // 粗暴的容量上限：这两个袋子只装布尔值，但一个跑了几千轮的会话不该无限长。
  var keys = Object.keys(bag);
  if (keys.length > 256) {
    for (var i = 0; i < 128; i++) {
      delete bag[keys[i]];
    }
  }
  return true;
}

vantaloom.toolNote(function (req) {
  if (!req || !req.ok) {
    return ""; // 工具自己就失败了，这时追一条诊断只会喧宾夺主
  }
  var paths = req.paths || [];
  if (paths.length === 0) {
    return "";
  }
  if (paths.length > TOOLNOTE_MAX_PATHS) {
    paths = paths.slice(0, TOOLNOTE_MAX_PATHS);
  }
  var res = call("/v1/lsp/diagnostics", {
    paths: paths,
    wait: false, // ← 绝不在这里等冷启动
    waitMs: TOOLNOTE_WAIT_MS
  });
  if (!res.ok) {
    return ""; // 端点自己出问题时保持安静：尾注不是报障通道，插件日志里有记录
  }
  var files = res.json.files || [];
  var counts = countsOf(res.json.summary);
  var checked = [];
  var warming = false;
  var missingKey = "";
  var missingReason = "";
  var worst = null;

  for (var i = 0; i < files.length; i++) {
    var f = files[i];
    if (f.status === "ok") {
      checked.push(f);
      var diags = f.diagnostics || [];
      for (var k = 0; k < diags.length; k++) {
        if (!worst || rank(diags[k].severity) < rank(worst.severity)) {
          worst = diags[k];
        }
      }
    } else if (f.status === "warming") {
      warming = true;
    } else if (f.status === "not-installed" || f.status === "no-server") {
      missingKey = req.conversationId + "|" + f.status + "|" + (f.language || baseName(f.path));
      missingReason = f.reason || "";
    }
  }

  // ① 有诊断：这是这条能力最主要的价值——改完当场知道有没有改坏。
  if (counts.errors + counts.warnings > 0) {
    var line = "刚改的文件有 " + countsPhrase(counts) + "。";
    if (worst) {
      line += "最严重的一条：" + baseName(worst.path) + ":" + worst.line + ":" + worst.column +
        " " + String(worst.message || "").replace(/\s+/g, " ");
    }
    line += "（完整清单见下一轮上下文的「代码诊断」块，或用 lsp_diagnostics 查。）";
    return clip(line, TOOLNOTE_MAX_BYTES);
  }

  // ② 检查过且干净：说一句。**不能沉默**——沉默与「没装/没查」分不开，
  //    而「我确实检查过并且通过了」是模型接下来做决定的依据。
  if (checked.length > 0) {
    var names = [];
    for (var c = 0; c < checked.length && c < 3; c++) {
      names.push(baseName(checked[c].path));
    }
    var more = checked.length > names.length ? " 等 " + checked.length + " 个文件" : "";
    return clip("语言服务器已检查 " + names.join("、") + more + "，没有错误或警告。", TOOLNOTE_MAX_BYTES);
  }

  // ③ 正在预热：只在本次运行说一次（否则每改一个文件就重复一遍）。
  if (warming && rememberOnce(warmedRuns, req.runId || req.conversationId)) {
    return "语言服务器正在为这个工程冷启动，本次没有检查刚改的文件；稍后可用 lsp_diagnostics 复查。";
  }

  // ④ 没装：只在本会话说一次（每次编辑重复一遍既吵又不可行动）。
  if (missingKey && rememberOnce(announcedMissing, missingKey)) {
    return clip("这些文件没有可用的语言服务器，本次未做语义检查：" + missingReason, TOOLNOTE_MAX_BYTES);
  }

  return "";
});

function rank(severity) {
  switch (severity) {
    case "error":
      return 0;
    case "warning":
      return 1;
    case "info":
      return 2;
    default:
      return 3;
  }
}

// ── 贡献面 ③：每轮上下文块 ─────────────────────────────────────────────────
//
// 宿主约束：全部贡献者合计 ≤1500 字节（按人数平分），内容由宿主缓存、在**轮外**
// 重算，且 handler 必须**幂等**（同样的状态返回同样的字符串）。
//
// 所以这里只做一件事：读一次工作区诊断概览——那个端点是**纯内存**的（不启动
// 服务器、不读文件、不等窗口），正好是「便宜可得的摘要」。
//
// ⚠️ 绝不在返回值里放时间戳/耗时/随机 id：那等于亲手关掉整台机器的提示词缓存。

var CONTEXT_MAX_BYTES = 1100;

vantaloom.contextBlock(function () {
  var res = call("/v1/lsp/diagnostics", { workspace: true });
  if (!res.ok) {
    return ""; // 拿不到就这一轮不说话（宿主会沿用上一次的内容）
  }
  var overview = res.json.workspace;
  if (!overview) {
    return "";
  }
  if (overview.cold) {
    // 冷的时候**什么都不说**：一句「此刻没有服务器在跑」每轮都在，占着预算却
    // 不提供任何可行动的信息。真要知道，模型可以调 lsp_servers。
    return "";
  }
  var counts = countsOf(overview.summary);
  if (counts.errors + counts.warnings + counts.infos + counts.hints === 0) {
    return clip("语言服务器（" + (overview.servers || []).join("、") + "）已检查 " +
      (overview.checkedFiles || 0) + " 个文件，当前没有诊断。" +
      "口径：只覆盖本会话里被打开/改动过的文件，不是全工程扫描。", CONTEXT_MAX_BYTES);
  }
  return clip(renderOverview(overview, 12), CONTEXT_MAX_BYTES);
});

// renderOverview 渲染工作区诊断概览（上下文块与 lsp_diagnostics 的 workspace
// 形态共用；maxFiles 控制列几个文件）。**输出只依赖入参**——幂等。
function renderOverview(overview, maxFiles) {
  var counts = countsOf(overview.summary);
  var lines = [];
  lines.push("当前工作区诊断：" + countsPhrase(counts) +
    "（服务器 " + (overview.servers || []).join("、") + "，已检查 " + (overview.checkedFiles || 0) + " 个文件）");
  var files = overview.files || [];
  for (var i = 0; i < files.length && i < maxFiles; i++) {
    var f = files[i];
    var diags = f.diagnostics || [];
    var e = 0;
    var w = 0;
    for (var k = 0; k < diags.length; k++) {
      if (diags[k].severity === "error") {
        e++;
      } else if (diags[k].severity === "warning") {
        w++;
      }
    }
    var row = "· " + f.path + "：" + (e ? e + " 错误" : "") + (e && w ? " / " : "") + (w ? w + " 警告" : "");
    if (!e && !w) {
      row = "· " + f.path + "：" + diags.length + " 条提示";
    }
    if (diags.length) {
      row += " — " + diags[0].line + ":" + diags[0].column + " " +
        String(diags[0].message || "").replace(/\s+/g, " ");
    }
    lines.push(row);
  }
  if (files.length > maxFiles) {
    lines.push("（另有 " + (files.length - maxFiles) + " 个文件有诊断，用 lsp_diagnostics 逐个查看。）");
  }
  if (overview.note) {
    lines.push("（" + overview.note + "）");
  }
  return lines.join("\n");
}
