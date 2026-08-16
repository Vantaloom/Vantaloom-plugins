// 天气查询示例插件 v3 —— fetch + storage + VTL 视图的完整示例。
//
// 约定（docs/vtl-spec.md §9）：
//  - entry 是单文件 JS（需要依赖时自行 bundle）；
//  - vantaloom.tool(name, handler) 为清单里声明的每个工具注册行为；
//  - vantaloom.view(viewId, dsl, {title, instance}) 推一帧视图：**dsl 是一段
//    VTL 文本**，同 (viewId, instance) 重推 = 同 EventID 原位刷新；
//  - vantaloom.viewAction(viewId, handler) 接视图上的动作，handler 形状
//    (action, payload, ctx)；payload 是表单里 `n:` 命名值收集成的对象，
//    `clk:` 按钮触发时是空对象；
//  - 动作名必须在清单 views[].actions 里，服务端按它执法（前端的禁用态只是外观）；
//    $init / $refresh 是宿主约定动作，无需声明——pane 空态自举发 $init，
//    周期/信号刷新发 $refresh。
//
// v3 演示点：**视图模型的计算全在 JS 里**——以前 spec 用 forEach 展开的三日预报表，
// 现在就是一个 map + join 把每一行拼进 DSL 字符串。插值、if/forEach、卡片本地
// state 这三样在 VTL 里都不存在，也不需要。

// —— VTL 文本小工具 ——
// q(): 把任意值放进**属性**里。属性值一律加引号（未加引号的值不得含 `:` 与空格），
// 引号内转义反斜杠与引号。用户/接口来的字符串必须走它，否则一个空格就把属性截断。
function q(value) {
  const text = value === undefined || value === null ? "" : String(value);
  return '"' + text.replace(/\\/g, "\\\\").replace(/"/g, '\\"') + '"';
}
// t(): 把任意值放进**正文**里。正文里的字面 `[` `]` 要写 `\[` `\]`。
function t(value) {
  const text = value === undefined || value === null ? "" : String(value);
  return text.replace(/\[/g, "\\[").replace(/\]/g, "\\]");
}

// instance 消毒：城市名转小写 slug（EventID 的一段，只留字母数字与连字符）。
function sanitizeInstance(city) {
  const slug = String(city || "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
  return slug || "default";
}

// 从 wttr.in 的 localObsDateTime（如 "2026-07-17 03:14 PM"）解析当地小时数。
// 解析失败回 0 —— 那样取的是今天从 0 点起的 8 个槽位，仍是完整 24h 窗口。
function parseLocalHour(text) {
  const m = /(\d{1,2}):\d{2}\s*(AM|PM)/i.exec(String(text || ""));
  if (!m) return 0;
  let h = parseInt(m[1], 10) % 12;
  if (/pm/i.test(m[2])) h += 12;
  return h;
}

function pickDesc(entry) {
  if (!entry) return "未知";
  return (
    (entry.lang_zh && entry.lang_zh[0] && entry.lang_zh[0].value) ||
    (entry.weatherDesc && entry.weatherDesc[0] && entry.weatherDesc[0].value) ||
    "未知"
  );
}

function pad2(n) {
  return n < 10 ? "0" + n : "" + n;
}

// 查询天气并组装视图模型。返回 { ok, model } —— 失败时 model 只带 city/error，
// 渲染成一块 note，永远可以直接推视图。
function fetchWeatherModel(city) {
  function fail(msg) {
    return { ok: false, model: { city: city, error: msg } };
  }

  let res;
  try {
    res = vantaloom.fetch(
      "https://wttr.in/" + encodeURIComponent(city) + "?format=j1",
      { headers: { "Accept-Language": "zh" } }
    );
  } catch (e) {
    return fail("网络请求失败：" + String((e && e.message) || e));
  }
  if (res.status !== 200) {
    return fail("天气服务返回 HTTP " + res.status + "，稍后重试。");
  }

  let raw;
  try {
    raw = JSON.parse(res.body);
  } catch (e) {
    return fail("天气服务响应无法解析：" + String(e));
  }

  const now = raw.current_condition && raw.current_condition[0];
  const days = raw.weather || [];
  if (!now) return fail("天气服务没有返回当前天况。");

  // 未来 24 小时逐 3 小时气温：把今明两天的 3 小时槽位摊平，
  // 从当前所在槽位起取 8 个（8 × 3h = 24h）。
  const slots = [];
  for (let d = 0; d < 2 && d < days.length; d++) {
    const hourly = days[d].hourly || [];
    for (let s = 0; s < hourly.length; s++) {
      const hour = Math.floor(parseInt(hourly[s].time || "0", 10) / 100);
      slots.push({ abs: d * 24 + hour, hour: hour, tempC: Number(hourly[s].tempC) });
    }
  }
  const startHour = Math.floor(parseLocalHour(now.localObsDateTime) / 3) * 3;
  const upcoming = slots.filter(function (s) { return s.abs >= startHour; }).slice(0, 8);
  const hourLabels = [];
  const hourTemps = [];
  for (let i = 0; i < upcoming.length; i++) {
    if (isNaN(upcoming[i].tempC)) continue;
    hourLabels.push(pad2(upcoming[i].hour % 24) + "时");
    hourTemps.push(upcoming[i].tempC);
  }

  // 三日预报：每天取 12:00 槽位的天况作当日代表。
  const forecast = [];
  for (let d = 0; d < 3 && d < days.length; d++) {
    const day = days[d];
    forecast.push({
      date: String(day.date || "").slice(5),
      max: day.maxtempC + "°C",
      min: day.mintempC + "°C",
      desc: pickDesc((day.hourly || [])[4]),
    });
  }

  return {
    ok: true,
    model: {
      city: city,
      desc: pickDesc(now),
      tempC: now.temp_C,
      feelsC: now.FeelsLikeC,
      humidity: now.humidity,
      windKmph: now.windspeedKmph,
      hourLabels: hourLabels,
      hourTemps: hourTemps,
      forecast: forecast,
      observedAt: String(now.localObsDateTime || ""),
    },
  };
}

// 视图模型 → VTL 文本。整段视图每次重发（刷新就是重发整段 DSL）。
function renderWeather(model) {
  const parts = [];
  parts.push("[card tt:" + q(model.city + " 天气") + "]");

  if (model.error) {
    parts.push("[note v:err tt:查询失败]");
    parts.push("[p " + t(model.error) + "]");
    parts.push("[/note]");
  } else {
    parts.push("[row gap:md]");
    parts.push("[stat l:气温 tx:" + q(model.tempC + "°C") + " sub:" + q("体感 " + model.feelsC + "°C") + " v:accent]");
    parts.push("[stat l:湿度 tx:" + q(model.humidity + "%") + "]");
    parts.push("[stat l:风速 tx:" + q(model.windKmph + " km/h") + "]");
    parts.push("[/row]");
    parts.push("[row]");
    parts.push("[badge tx:" + q(model.desc) + " v:ok]");
    parts.push("[muted 观测于 " + t(model.observedAt) + "]");
    parts.push("[/row]");

    if (model.hourTemps.length > 0) {
      parts.push(
        "[chart typ:line tt:\"未来 24 小时气温\" cats:" + q(model.hourLabels.join(",")) +
        " vals:" + q(model.hourTemps.join(",")) + " unit:" + q("°C") + "]"
      );
    }

    if (model.forecast.length > 0) {
      parts.push("[sec tt:三日预报]");
      parts.push("[table stripe]");
      parts.push("[tr hd][td 日期][td 最高][td 最低][td 天况][/tr]");
      // 以前这里是 spec 里的 forEach，现在就是一个循环：一行 DSL 一行数据。
      for (let i = 0; i < model.forecast.length; i++) {
        const row = model.forecast[i];
        parts.push(
          "[tr][td " + t(row.date) + "][td " + t(row.max) + "][td " + t(row.min) +
          "][td " + t(row.desc) + "][/tr]"
        );
      }
      parts.push("[/table]");
      parts.push("[/sec]");
    }
  }

  parts.push("[hr]");
  // 表单提交时收集 `n:` 命名的输入值一次性交给动作 query。
  parts.push("[form sub:query]");
  parts.push("[input n:city ph:\"城市（英文或拼音）\" val:" + q(model.city) + " req]");
  parts.push("[btn tx:查询 typ:submit v:primary]");
  parts.push("[/form]");
  parts.push("[btn tx:刷新 clk:refresh]");
  parts.push("[/card]");
  return parts.join("\n");
}

// 每插件私有 KV：记录最近城市（$init 用）与查询历史（演示跨调用持久化）。
function rememberCity(city, model) {
  vantaloom.storage.set("lastCity", city);
  const history = vantaloom.storage.get("history") || [];
  history.unshift({ city: city, at: new Date().toISOString(), tempC: model.tempC });
  vantaloom.storage.set("history", history.slice(0, 20));
}

function pushWeather(city, instance) {
  const result = fetchWeatherModel(city);
  if (result.ok) rememberCity(city, result.model);
  vantaloom.view("weather", renderWeather(result.model), {
    title: result.ok ? city + " 天气" : "天气查询",
    instance: instance || sanitizeInstance(city),
  });
  return result;
}

vantaloom.tool("weather_lookup", async ({ city }) => {
  const target = String(city || "").trim();
  if (!target) return "请提供城市名（英文或拼音），例如 beijing。";

  const result = fetchWeatherModel(target);
  if (!result.ok) return result.model.error;
  rememberCity(target, result.model);

  // 视图推送失败（如事件权限被收回）时静默降级——工具的文本结果本身已完整。
  let shown = true;
  try {
    vantaloom.view("weather", renderWeather(result.model), {
      title: target + " 天气",
      instance: sanitizeInstance(target),
    });
  } catch (e) {
    shown = false;
    vantaloom.log("warn", "推送天气视图失败: " + String(e));
  }

  const m = result.model;
  vantaloom.log("info", "queried " + target);
  return (
    target + "：" + m.desc + "，气温 " + m.tempC + "°C（体感 " + m.feelsC +
    "°C），湿度 " + m.humidity + "%，风速 " + m.windKmph + " km/h" +
    (shown ? "（已在对话中推出可交互的天气视图）" : "")
  );
});

// 动作回路：刷新 / 表单查询 / pane 空态 $init 自举 / 周期 $refresh。
// 动作路径永远推视图：失败推带 note 的视图，用户在视图上就能看到原因并重试。
vantaloom.viewAction("weather", async (action, payload, ctx) => {
  let city = "";
  if (action === "query" || action === "refresh") {
    city = String((payload && payload.city) || "").trim();
  }
  if (!city) {
    // $init / $refresh / 空输入：用上次查询过的城市，首次使用回落 beijing。
    city = String(vantaloom.storage.get("lastCity") || "beijing");
  }
  pushWeather(city, (ctx && ctx.instance) || sanitizeInstance(city));
});
