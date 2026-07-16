// 天气查询示例插件 v2 —— fetch + storage + 声明式卡片的完整示例。
//
// 约定（docs/plugin-system-design.md §2.1 / §5）：
//  - entry 是单文件 JS（需要依赖时自行 bundle）；
//  - vantaloom.tool(name, handler) 为清单里声明的每个工具注册行为；
//  - vantaloom.card(cardId, data, {title, instance}) 推卡：spec 从清单声明的
//    cards/weather.json 读取，同 (cardId, instance) 重推 = 同 EventID 原位刷新；
//  - vantaloom.cardAction(cardId, handler) 接卡面按钮动作；$init 是约定动作，
//    pane 空态自举时由前端发起，插件应推出首帧卡片；
//  - 宿主 API 同步返回，async handler 完全可用；未授权能力抛可 catch 的异常。
//
// v2 演示点：工具结果 + 卡片双输出；卡面表单（TextInput 的 state 经动作 args
// 回流插件）；查询失败推带 error 的卡（spec 里的 Alert 分支）而不是抛裸错；
// storage 记住 lastCity 供 $init 使用。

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

// 查询天气并组装卡片视图数据。
// 返回 { ok:true, data, summary } 或 { ok:false, data }——失败时 data 带
// error 字段（卡片 spec 的 Alert 分支），永远可以直接推卡。
function fetchWeatherView(city) {
  function fail(msg) {
    return { ok: false, data: { heading: "天气查询", city: city, error: msg } };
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

  const desc = pickDesc(now);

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
  const hourlyTemps = [];
  const hourlyLabels = [];
  for (let i = 0; i < upcoming.length; i++) {
    if (isNaN(upcoming[i].tempC)) continue;
    hourlyTemps.push(upcoming[i].tempC);
    hourlyLabels.push(pad2(upcoming[i].hour % 24) + "时");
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

  const data = {
    heading: city + " 天气",
    city: city,
    current: {
      tempC: now.temp_C,
      feelsC: now.FeelsLikeC,
      humidity: now.humidity,
      windKmph: now.windspeedKmph,
      desc: desc,
    },
    hourlyTemps: hourlyTemps,
    hourlyLabels: hourlyLabels,
    forecast: forecast,
  };
  const summary =
    city + "：" + desc + "，气温 " + now.temp_C + "°C（体感 " + now.FeelsLikeC +
    "°C），湿度 " + now.humidity + "%，风速 " + now.windspeedKmph + " km/h";
  return { ok: true, data: data, summary: summary };
}

// 每插件私有 KV：记录最近城市（$init 用）与查询历史（演示跨调用持久化）。
function rememberCity(city, view) {
  vantaloom.storage.set("lastCity", city);
  const history = vantaloom.storage.get("history") || [];
  history.unshift({ city: city, at: new Date().toISOString(), tempC: view.data.current.tempC });
  vantaloom.storage.set("history", history.slice(0, 20));
}

vantaloom.tool("weather_lookup", async ({ city }) => {
  const target = String(city || "").trim();
  if (!target) return "请提供城市名（英文或拼音），例如 beijing。";

  const view = fetchWeatherView(target);
  if (!view.ok) return view.data.error;
  rememberCity(target, view);

  // 卡片推送失败（如事件权限被收回）时静默降级——工具的文本结果本身已完整。
  let carded = true;
  try {
    vantaloom.card("weather", view.data, {
      title: target + " 天气",
      instance: sanitizeInstance(target),
    });
  } catch (e) {
    carded = false;
    vantaloom.log("warn", "推送天气卡失败: " + String(e));
  }

  vantaloom.log("info", "queried " + target);
  return view.summary + (carded ? "（已在对话中推出可交互的天气卡片）" : "");
});

// 卡片动作回路：刷新 / 卡面表单查询 / pane 空态 $init 自举。
// 动作路径永远推卡：失败推带 error 的卡，用户在卡上就能看到原因并重试。
vantaloom.cardAction("weather", async (actionId, args, ctx) => {
  if (actionId !== "refresh" && actionId !== "query" && actionId !== "$init") {
    vantaloom.log("warn", "未知卡片动作: " + actionId);
    return;
  }

  let city = "";
  if (actionId === "refresh" || actionId === "query") {
    city = String((args && args.city) || "").trim();
  }
  if (!city) {
    // $init 或空输入：用上次查询过的城市，首次使用回落 beijing。
    city = String(vantaloom.storage.get("lastCity") || "beijing");
  }

  const view = fetchWeatherView(city);
  if (view.ok) rememberCity(city, view);
  vantaloom.card("weather", view.data, {
    title: view.ok ? city + " 天气" : "天气查询",
    instance: (ctx && ctx.instance) || sanitizeInstance(city),
  });
});
