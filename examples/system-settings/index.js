// 示例插件 · 系统设置（system-settings）—— 字段级白名单端点的薄壳。
//
// **它不随运行时内嵌**：装在 examples/plugins/ 下，用户自己装才有；不装则宿主里
// 一行代码都不认识它。它依赖的 /v1/agent-settings/* 是通用宿主能力，任何插件申请
// 到 scope 都能调——把执法点放在宿主而不是这份 JS 里，正是这个样例要演示的东西。
//
// 三个工具各调一条 /v1/agent-settings 端点。**可改范围的执法点不在这里**：
// 白名单写死在宿主 Go 侧（agentconfig/agentfields.go），插件 JS 改得动的东西
// 都不算执法点。本文件只负责把参数转发、把宿主的诚实回执转述成 agent 可读的
// 中文文本——包括拒绝的理由，那些理由要能原样说给用户听。
//
// 诚实性纪律（本仓反复踩的坑）：
//   - 宿主拒了就如实说「改不了 + 为什么 + 用户去哪儿改」，绝不改写成含糊的
//     「已处理」。
//   - 整批原子：宿主说 applied=false 就是**一个字节都没改**，不许转述成
//     「部分成功」。
//   - 说不出口的能力不要暗示：外观主题/布局/语言这类前端偏好后端够不着，
//     宿主的 denied 清单里明写了，照实转述。
//
// goja 语法面：ES5 var/function、无可选链、无模板字符串；vantaloom.api 同步
// 阻塞，返回 {status, ok, json, text}。
"use strict";

// ── 通用小工具 ───────────────────────────────────────────────────────────────

// apiError：非 2xx 时如实回显服务端 {error} 文案，缺失则给 HTTP 状态兜底。
function apiError(res) {
  var msg = res && res.json && res.json.error;
  if (typeof msg === "string" && msg !== "") {
    return msg;
  }
  var status = (res && res.status) || 0;
  return "请求失败（HTTP " + status + "）";
}

function strArg(args, key) {
  return args && typeof args[key] === "string" ? args[key] : "";
}

// call：统一的请求封装。宿主拒绝会抛，这里转成可读文本而不是让工具整个炸掉。
function call(path, options) {
  try {
    return vantaloom.api(path, options);
  } catch (e) {
    return { ok: false, status: 0, json: { error: "调用宿主设置端点失败：" + String((e && e.message) || e) } };
  }
}

// formatValue：把一个设置值渲染成人能读的样子（布尔/数值带单位/枚举带说明）。
function formatValue(field, value) {
  if (value === null || value === undefined) {
    return "（无）";
  }
  if (field && field.kind === "enum") {
    var options = field.options || [];
    for (var i = 0; i < options.length; i++) {
      if (options[i].value === value) {
        return String(value) + "（" + String(options[i].label) + "）";
      }
    }
    return String(value);
  }
  if (typeof value === "boolean") {
    return value ? "开启（true）" : "关闭（false）";
  }
  if (field && field.kind === "int") {
    var unit = field.unit ? " " + String(field.unit) : "";
    if (value === 0 && field.zeroMeans) {
      return "0" + unit + "（= " + String(field.zeroMeans) + "）";
    }
    return String(value) + unit;
  }
  return String(value);
}

// rangeLine：一行取值域说明。
function rangeLine(field) {
  if (field.kind === "bool") {
    return "取值：true / false";
  }
  if (field.kind === "enum") {
    var options = field.options || [];
    var parts = [];
    for (var i = 0; i < options.length; i++) {
      parts.push(String(options[i].value) + "＝" + String(options[i].label));
    }
    return "取值：" + parts.join("，");
  }
  var unit = field.unit ? " " + String(field.unit) : "";
  var line = "取值：整数 " + field.min + "–" + field.max + unit;
  if (field.zeroMeans) {
    line += "，或 0 表示「" + String(field.zeroMeans) + "」";
  }
  return line;
}

// deniedLines：把宿主的「碰不到的设置」清单铺成行。这一段必须原样转述给用户
// ——它是「我为什么改不了这个」的唯一权威答案。
function deniedLines(denied) {
  var lines = [];
  var list = denied || [];
  if (list.length === 0) {
    return lines;
  }
  lines.push("");
  lines.push("── 碰不到的设置（这些我改不了，得用户自己去改）──");
  for (var i = 0; i < list.length; i++) {
    var topic = list[i] || {};
    lines.push("· " + String(topic.title || topic.id || ""));
    if (topic.reason) {
      lines.push("  为什么：" + String(topic.reason));
    }
    if (topic.where) {
      lines.push("  用户自己改：" + String(topic.where));
    }
  }
  return lines;
}

// matchesQuery：按子串过滤（键名/中文名/分组/说明都参与匹配）。
function matchesQuery(field, query) {
  if (!query) {
    return true;
  }
  var q = query.toLowerCase();
  var hay = [field.key, field.label, field.section, field.help].join(" ").toLowerCase();
  return hay.indexOf(q) >= 0;
}

// ── settings_list ────────────────────────────────────────────────────────────

vantaloom.tool("settings_list", function (args) {
  var query = strArg(args, "query").trim();

  var res = call("/v1/agent-settings", { method: "GET" });
  if (!res || !res.ok) {
    return apiError(res);
  }
  var body = res.json || {};
  var fields = body.fields || [];

  var shown = [];
  for (var i = 0; i < fields.length; i++) {
    if (matchesQuery(fields[i], query)) {
      shown.push(fields[i]);
    }
  }

  var lines = [];
  if (query && shown.length === 0) {
    lines.push("按「" + query + "」没有匹配到任何可改设置项（共 " + fields.length + " 项可改）。");
    lines.push("下面是我够不着的那些设置——用户要改的可能正落在这里：");
    var deniedOnly = deniedLines(body.denied);
    for (var d = 0; d < deniedOnly.length; d++) {
      lines.push(deniedOnly[d]);
    }
    return lines.join("\n");
  }

  if (query) {
    lines.push("匹配「" + query + "」的可改设置项 " + shown.length + " 项（可改总数 " + fields.length + "）：");
  } else {
    lines.push("我可以自己修改的系统设置共 " + fields.length + " 项：");
  }

  var section = "";
  for (var j = 0; j < shown.length; j++) {
    var field = shown[j];
    if (field.section !== section) {
      section = field.section;
      lines.push("");
      lines.push("【" + String(section) + "】");
    }
    lines.push("- " + String(field.key) + "（" + String(field.label) + "）");
    lines.push("  当前：" + formatValue(field, field.value) + "　出厂默认：" + formatValue(field, field["default"]));
    lines.push("  " + rangeLine(field));
    if (field.help) {
      lines.push("  " + String(field.help));
    }
  }

  var tail = deniedLines(body.denied);
  for (var k = 0; k < tail.length; k++) {
    lines.push(tail[k]);
  }
  if (body.note) {
    lines.push("");
    lines.push("说明：" + String(body.note));
  }
  return lines.join("\n");
});

// ── settings_get ─────────────────────────────────────────────────────────────

vantaloom.tool("settings_get", function (args) {
  var key = strArg(args, "key").trim();
  if (!key) {
    return "缺少 key 参数：请给出要读取的设置键（形如 notifications.enabled）。可用 settings_list 查看全部可改项。";
  }

  var res = call("/v1/agent-settings/" + encodeURIComponent(key), { method: "GET" });
  if (!res || !res.ok) {
    // 403 = 这个设置**存在**但 agent 碰不到；宿主已经把理由与「用户去哪儿改」
    // 写在响应里，这里原样转述——不许含糊成「读取失败」。
    var j = (res && res.json) || {};
    if (res && res.status === 403) {
      var out = [String(j.error || ("设置项 " + key + " 不在我的可改范围内"))];
      if (j.where) {
        out.push("用户自己改：" + String(j.where));
      }
      return out.join("\n");
    }
    return apiError(res);
  }

  var field = res.json || {};
  var lines = [];
  lines.push(String(field.key) + "（" + String(field.label) + "）· 分组：" + String(field.section));
  lines.push("当前值：" + formatValue(field, field.value));
  lines.push("出厂默认：" + formatValue(field, field["default"]));
  lines.push(rangeLine(field));
  if (field.help) {
    lines.push(String(field.help));
  }
  return lines.join("\n");
});

// ── settings_set ─────────────────────────────────────────────────────────────

// normalizeChanges：接受 changes 对象或 key/value 一对；changes 被某些供应商
// stringify 成字符串时尝试解析，失败就请求重发（绝不猜）。
function normalizeChanges(args) {
  var a = args || {};
  var changes = a.changes;
  if (typeof changes === "string") {
    var raw = changes.trim();
    if (raw === "") {
      changes = undefined;
    } else {
      try {
        changes = JSON.parse(raw);
      } catch (e) {
        return {
          error:
            "changes 参数不是合法 JSON：请把它作为 JSON 对象重发，" +
            "形如 {\"notifications.enabled\": false, \"search.maxResults\": 12}。"
        };
      }
    }
  }
  var payload = {};
  var any = false;
  if (changes && typeof changes === "object" && !Array.isArray(changes)) {
    var merged = {};
    for (var k in changes) {
      if (Object.prototype.hasOwnProperty.call(changes, k)) {
        merged[k] = changes[k];
        any = true;
      }
    }
    payload.changes = merged;
  } else if (changes !== undefined && changes !== null) {
    return { error: "changes 必须是一个 {设置键: 新值} 的 JSON 对象（数组/标量都不行）。" };
  }

  var key = strArg(a, "key").trim();
  if (key !== "") {
    payload.key = key;
    payload.value = a.value;
    any = true;
  } else if (a.value !== undefined && a.value !== null) {
    return { error: "只给了 value 没给 key：请补上要修改的设置键，或改用 changes 对象。" };
  }

  if (!any) {
    return {
      error:
        "没有要修改的设置项：请给 changes 一个 {设置键: 新值} 对象，或给一对 key / value。" +
        "可改的键用 settings_list 查。"
    };
  }
  return { payload: payload };
}

// resultLines：把逐项回执铺成行。成功项报「旧 → 新」，失败项报原因。
function resultLines(results, applied) {
  var lines = [];
  var list = results || [];
  for (var i = 0; i < list.length; i++) {
    var row = list[i] || {};
    var name = String(row.key || "");
    if (row.label) {
      name += "（" + String(row.label) + "）";
    }
    if (row.ok && applied) {
      if (row.unchanged) {
        lines.push("- " + name + "：原本就是 " + formatValue(null, row["new"]) + "，未发生变化");
      } else {
        lines.push(
          "- " + name + "：" + formatValue(null, row.old) + " → " + formatValue(null, row["new"])
        );
      }
      continue;
    }
    lines.push("- " + name + "：未修改。" + String(row.error || "（宿主未给出原因）"));
  }
  return lines;
}

vantaloom.tool("settings_set", function (args) {
  var norm = normalizeChanges(args);
  if (norm.error) {
    return norm.error;
  }

  var res = call("/v1/agent-settings/set", { method: "POST", body: norm.payload });
  var body = (res && res.json) || {};

  // 整批被拒：宿主保证**一个字节都没改**，这里必须把它说成「全部未修改」，
  // 绝不能转述成「部分成功」。
  if (!res || !res.ok) {
    var results = body.results;
    if (!results || results.length === 0) {
      return "设置未修改：" + apiError(res);
    }
    var failLines = ["设置一项都没改（整批原子：这一批里有项目被拒，为免留下改了一半的状态，全部放弃）："];
    var rows = resultLines(results, false);
    for (var i = 0; i < rows.length; i++) {
      failLines.push(rows[i]);
    }
    if (body.note) {
      failLines.push(String(body.note));
    }
    failLines.push(
      "若被拒的原因是「不在可改范围」，请如实告诉用户这一项我改不了以及他该去哪儿自己改——不要换个键名重试，也不要绕道去写配置文件。"
    );
    return failLines.join("\n");
  }

  var okLines = [];
  var changed = typeof body.changed === "number" ? body.changed : 0;
  if (changed > 0) {
    okLines.push("已修改 " + changed + " 项设置，立刻生效：");
  } else {
    okLines.push("设置已提交，但内容没有实际变化：");
  }
  var okRows = resultLines(body.results, true);
  for (var j = 0; j < okRows.length; j++) {
    okLines.push(okRows[j]);
  }
  if (body.note) {
    okLines.push(String(body.note));
  }
  okLines.push(
    "提醒：这是设置改动不是文件改动，不在会话回退范围内——要撤销就再调一次改回上面的旧值。" +
      "用户若正开着设置页，那边读的是 30 秒缓存可能还显示旧值；他此刻在设置页点保存会用界面上的旧值把这次改动覆盖回去。"
  );
  return okLines.join("\n");
});
