// 天气查询示例插件 —— Vantaloom 插件的最小完整示例。
//
// 约定（docs/plugin-system-design.md §2.1）：
//  - entry 是单文件 JS（需要依赖时自行 bundle）；
//  - 通过 vantaloom.tool(name, handler) 为清单里声明的每个工具注册行为；
//  - 宿主 API 同步返回，async handler 完全可用（await 宿主调用即可）；
//  - 能力必须在 plugin.json 的 permissions 里声明并经用户授权，
//    未授权的调用会抛出可 catch 的异常。

vantaloom.tool("weather_lookup", async ({ city }) => {
  const target = String(city || "").trim();
  if (!target) return "请提供城市名（英文或拼音），例如 beijing。";

  // 每插件私有 KV：记录最近查询，演示跨调用持久化。
  const history = vantaloom.storage.get("history") || [];

  const res = vantaloom.fetch(
    "https://wttr.in/" + encodeURIComponent(target) + "?format=j1",
    { headers: { "Accept-Language": "zh" } }
  );
  if (res.status !== 200) {
    return "天气服务返回 HTTP " + res.status + "，稍后重试。";
  }

  let data;
  try {
    data = JSON.parse(res.body);
  } catch (e) {
    return "天气服务响应无法解析：" + String(e);
  }
  const now = data.current_condition && data.current_condition[0];
  if (!now) return "天气服务没有返回当前天况。";

  const desc =
    (now.lang_zh && now.lang_zh[0] && now.lang_zh[0].value) ||
    (now.weatherDesc && now.weatherDesc[0] && now.weatherDesc[0].value) ||
    "未知";
  const line =
    target +
    "：" +
    desc +
    "，气温 " +
    now.temp_C +
    "°C（体感 " +
    now.FeelsLikeC +
    "°C），湿度 " +
    now.humidity +
    "%，风速 " +
    now.windspeedKmph +
    " km/h";

  history.unshift({ city: target, at: new Date().toISOString(), tempC: now.temp_C });
  vantaloom.storage.set("history", history.slice(0, 20));

  // 会话事件：在对话流里留一张可见的插件卡片行（P2 声明式卡片的前身）。
  try {
    vantaloom.emit("weather", {
      title: target + " " + now.temp_C + "°C " + desc,
      payload: { city: target, tempC: now.temp_C, desc: desc },
      eventId: "weather-" + target,
    });
  } catch (e) {
    // 事件权限未授予时静默降级——工具结果本身已经完整。
    vantaloom.log("warn", "emit 失败: " + String(e));
  }

  vantaloom.log("info", "queried " + target);
  return line;
});
