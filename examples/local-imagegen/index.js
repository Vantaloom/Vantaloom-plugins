// 本地生图 —— 画布节点示例插件（P7c）。
//
// 这份样例回答一个具体问题：**我自己装好的本地推理服务，怎么变成设计画布上一个
// 参数可调、和现有节点用起来没区别的节点？**
//
// ⚠️ 先说清楚边界：**Vantaloom 不下载任何模型权重**。这个插件里没有推理，它只是
// 一根接线——把画布上的参数与图片交给你自己跑起来的那个服务，再把结果接回画布。
// 服务本体（A1111 / ComfyUI / 你自己写的一个 FastAPI）与权重都由你自己准备。
// 完全不装任何服务时，把 backend 留在 demo：整条链路照样跑通，只是出图是一张写着
// 参数的占位图。
//
// ---------------------------------------------------------------------------
// 一、三段式：为什么长任务必须拆成 start / poll / cancel
// ---------------------------------------------------------------------------
//
// **每一次进插件的调用都必须毫秒级返回。** 这不是风格建议，是这条能力唯一能工作
// 的形状，理由有三条，每条都对着一个具体的坏结局：
//
//   1. goja 是**单线程**的，一次调用独占这个插件的实例锁。把二十分钟的采样整段写在
//      handler 里，这个插件的工具、视图、斜杠命令会一起冻二十分钟——用户看到的是
//      「装了这个插件之后，它的斜杠命令再也没反应了」。
//   2. 宿主给每一次调用套了**单次预算**（默认 300 秒）。写在 handler 里的长跑会被
//      直接打断，而且打断点在采样中途，什么都拿不到。
//   3. 宿主的 run 管理器只按 start → poll → done 推进。不返回就没有 poll，
//      也就没有进度条；用户点的「取消」也没有任何人收得到。
//
// 所以真正在跑的东西必须住在插件外面：这里是那个本地服务。`start` 只做「把活派
// 出去、拿一个句柄回来」，`poll` 只做「问一句进度」，**等待发生在宿主那侧**。
//
// 📌 由此推出一条选型规则，装服务之前就该知道：
//    **JS 运行时接不住「阻塞式」的推理 API。** A1111 的 `POST /sdapi/v1/txt2img`
//    是一路阻塞到出图才返回的，而 goja 里既没有线程也没有定时器，`start` 无法把它
//    挂到后台。要接这种服务，用 **sidecar 运行时**（Python/Node 子进程可以自己开
//    线程，start 立刻返回、poll 查自己的作业表）——边车同样能声明 canvasNodes，
//    协议见 README 末尾。本例走的是「提交作业 → 轮询」那种服务。
//
// ---------------------------------------------------------------------------
// 二、端口能装什么
// ---------------------------------------------------------------------------
//
//   image  图片字节（base64，无 data: 前缀；带 data: 前缀宿主也认）。宿主解码后
//          写进**画布资产库**（内容哈希 id + mime 白名单），画布文档里只留 assetId。
//   text   内联文本，上限 64KB。
//   json   内联结构化数据，上限 256KB。
//
// ⚠️ **非图片的二进制落不了资产库**：白名单只认 png/jpeg/webp/gif/svg/avif/bmp，
//    放宽它是一个安全决定（让任意 mime 落地等于开了个任意文件托管）。所以蒙版、
//    深度图、张量、潜空间这类东西有三条出路：
//      - 能画成图就画成图（蒙版存成灰度 PNG 走 image 口，画布上还能直接看）；
//      - 小的结构化产物走 json(≤256KB) / text(≤64KB) 口；
//      - 大的自己存（插件私有 KV，或者干脆留在你那个服务里），端口上只回一个引用。
//
// ---------------------------------------------------------------------------
// 三、宿主替你做了什么（所以这里不必再做一遍）
// ---------------------------------------------------------------------------
//
//   - 参数按清单校验：类型/范围/枚举候选值/必填在场；未声明的键**响亮拒绝**而不是
//     忽略（拼错的参数名被静默丢掉 = 「我明明调了强度它怎么没变」）。
//   - 默认值补齐：handler 收到的 params 里，凡是清单写了 default 的都已经有值。
//   - 必填输入口没连线：宿主直接拒跑并点名是哪个口，插件代码一行都不会执行。
//   - 图片输入解码：连上来的画布资产已经被读成 base64 交到 inputs 里。插件**够不到**
//     画布目录——canvas 权限给的是「你的节点能拿到接上去的那几个产物」。
//   - 图片产物落库、进度渲染、取消、以及运行时重启后那次运行标成 lost。
//
// ---------------------------------------------------------------------------

// ── 小工具（goja 里没有 TextEncoder / Buffer / btoa，自己来）─────────────────

const B64_ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

// utf8Bytes：JS 字符串 → UTF-8 字节数组（代理对要合成一个码点，否则中文/emoji 会坏）。
function utf8Bytes(text) {
  const out = [];
  for (let i = 0; i < text.length; i++) {
    let code = text.charCodeAt(i);
    if (code >= 0xd800 && code <= 0xdbff && i + 1 < text.length) {
      const low = text.charCodeAt(i + 1);
      if (low >= 0xdc00 && low <= 0xdfff) {
        code = 0x10000 + ((code - 0xd800) << 10) + (low - 0xdc00);
        i++;
      }
    }
    if (code < 0x80) {
      out.push(code);
    } else if (code < 0x800) {
      out.push(0xc0 | (code >> 6), 0x80 | (code & 0x3f));
    } else if (code < 0x10000) {
      out.push(0xe0 | (code >> 12), 0x80 | ((code >> 6) & 0x3f), 0x80 | (code & 0x3f));
    } else {
      out.push(0xf0 | (code >> 18), 0x80 | ((code >> 12) & 0x3f), 0x80 | ((code >> 6) & 0x3f), 0x80 | (code & 0x3f));
    }
  }
  return out;
}

// base64：字节数组 → base64 字符串（图片口要的就是它）。
function base64(bytes) {
  let out = "";
  for (let i = 0; i < bytes.length; i += 3) {
    const b0 = bytes[i];
    const b1 = i + 1 < bytes.length ? bytes[i + 1] : -1;
    const b2 = i + 2 < bytes.length ? bytes[i + 2] : -1;
    out += B64_ALPHABET[b0 >> 2];
    out += B64_ALPHABET[((b0 & 3) << 4) | ((b1 < 0 ? 0 : b1) >> 4)];
    out += b1 < 0 ? "=" : B64_ALPHABET[((b1 & 15) << 2) | ((b2 < 0 ? 0 : b2) >> 6)];
    out += b2 < 0 ? "=" : B64_ALPHABET[b2 & 63];
  }
  return out;
}

function xmlEscape(value) {
  return String(value === undefined || value === null ? "" : value)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function clip(text, limit) {
  const s = String(text === undefined || text === null ? "" : text);
  return s.length <= limit ? s : s.slice(0, limit) + "…";
}

function clamp(value, low, high) {
  const n = Number(value);
  if (!isFinite(n)) return low;
  return n < low ? low : n > high ? high : n;
}

// ── 作业表 ──────────────────────────────────────────────────────────────────
//
// 作业**活在插件实例的内存里**，刻意不落 storage：一条作业记录里挂着参考图的
// base64，几 MB 一条，而它的寿命只有一次运行。代价写在明处——插件被重载
//（升级、改配置、重新授权都会重载）之后，`poll` 会认不出旧句柄。那时它报的是一句
// 说得清原因的错误，而不是一个永远转下去的进度条。
const jobs = Object.create(null);
let jobSeq = 0;

function newJobId() {
  jobSeq += 1;
  return "job-" + Date.now().toString(36) + "-" + jobSeq;
}

function takeJob(id) {
  const job = jobs[id];
  if (!job) {
    throw new Error(
      "作业 " + id + " 不认识了。作业表活在插件实例的内存里，而插件在这次运行期间被重载过" +
        "（升级 / 改配置 / 重新授权都会重载）。请重新运行这个节点。",
    );
  }
  return job;
}

// ── 后端一：demo（不连任何服务）────────────────────────────────────────────

// demoDuration 让「跑多久」跟着步数走，这样拖动滑块能立刻在进度条上看出区别。
function demoDuration(steps) {
  return 1200 + clamp(steps, 1, 60) * 120;
}

// demoImage 画一张写着参数的占位卡。用 SVG 是因为它是资产白名单里**唯一**能在
// 纯 JS 里徒手拼出来的图片格式（png/webp 都要压缩器）。
//
// SVG 的像素尺寸解不出来（宿主只对位图解 width/height），画布会自己量——这就是
// AssetRef.Width/Height 为 0 时前端回落的那条路。
function demoImage(params, refs) {
  const width = 640;
  const height = 400;
  const lines = [
    "steps " + params.steps + " · cfg " + params.cfg + " · " + params.sampler,
    "seed " + params.seed + (params.tile ? " · 无缝平铺" : ""),
    "参考图 " + refs.length + " 张",
  ];
  const parts = [];
  parts.push('<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" ');
  parts.push('viewBox="0 0 ' + width + " " + height + '" width="' + width + '" height="' + height + '">');
  parts.push('<rect width="' + width + '" height="' + height + '" fill="#12131a"/>');
  parts.push('<rect x="16" y="16" width="' + (width - 32) + '" height="' + (height - 32) + '" ');
  parts.push('fill="none" stroke="#7C5CFF" stroke-width="2" rx="12"/>');
  // 第一张参考图贴出来：这是「宿主真的把连上来的画布资产解成字节交给了插件」
  // 最直观的证据。只贴一张是为了不让占位图本身变成几 MB。
  if (refs.length > 0 && refs[0].base64) {
    const mime = refs[0].mimeType || "image/png";
    parts.push('<image x="' + (width - 168) + '" y="40" width="128" height="128" ');
    parts.push('preserveAspectRatio="xMidYMid slice" ');
    parts.push('xlink:href="data:' + xmlEscape(mime) + ";base64," + refs[0].base64 + '"/>');
  }
  parts.push('<text x="40" y="72" fill="#7C5CFF" font-family="sans-serif" font-size="15">demo 占位图（没有连任何推理服务）</text>');
  parts.push('<text x="40" y="126" fill="#f2f3f7" font-family="sans-serif" font-size="26">');
  parts.push(xmlEscape(clip(params.prompt, 28)));
  parts.push("</text>");
  if (params.negative) {
    parts.push('<text x="40" y="158" fill="#8a8fa3" font-family="sans-serif" font-size="15">— ');
    parts.push(xmlEscape(clip(params.negative, 40)));
    parts.push("</text>");
  }
  for (let i = 0; i < lines.length; i++) {
    parts.push('<text x="40" y="' + (240 + i * 30) + '" fill="#8a8fa3" font-family="monospace" font-size="15">');
    parts.push(xmlEscape(lines[i]));
    parts.push("</text>");
  }
  return base64(utf8Bytes(parts.join("")));
}

// ── 后端二：http-job（你自己的服务）────────────────────────────────────────
//
// 约定的是**作业式**协议（协议全文见 README）：
//
//   POST {endpoint}/jobs        → 200 {"jobId":"…"}
//   GET  {endpoint}/jobs/{id}   → 200 {"status":"running","progress":0.4,"note":"…"}
//                                    {"status":"done","images":["<base64>"]}
//                                    {"status":"failed","error":"…"}
//   POST {endpoint}/jobs/{id}/cancel  （尽力而为，返回值不消费）
//
// 📌 **图片一定要走 base64 JSON，不能回裸字节。** 宿主的 fetch 门面把响应体当
//    字符串交给 JS，一段 PNG 的原始字节过一遍 UTF-8 解码就废了。ComfyUI 的
//    `/view` 正是回裸字节的，所以那条路要在你自己的适配层里先转成 base64。
//
// 要接你自己的服务，**改的就是下面这三个函数**。

function httpJobStart(params, refs) {
  const body = {
    prompt: params.prompt,
    negative_prompt: params.negative || "",
    steps: params.steps,
    cfg_scale: params.cfg,
    seed: params.seed,
    sampler_name: params.sampler,
    tiling: params.tile,
    // 参考图按 base64 原样转交（宿主已经从画布资产库里读好了）。
    init_images: refs.map((ref) => ref.base64),
  };
  const reply = requestJSON(params.endpoint, "/jobs", "POST", body);
  const jobId = reply && (reply.jobId || reply.job_id || reply.id);
  if (!jobId) {
    throw new Error(
      "服务受理了请求但没有回作业 id（期望 {\"jobId\":\"…\"}）。收到的是：" + clip(JSON.stringify(reply), 300),
    );
  }
  return String(jobId);
}

function httpJobPoll(params, remoteId) {
  const reply = requestJSON(params.endpoint, "/jobs/" + encodeURIComponent(remoteId), "GET", null);
  const status = reply && reply.status;
  if (status === "failed" || status === "error") {
    throw new Error("推理服务报告作业失败：" + clip((reply && reply.error) || "（服务没有给原因）", 400));
  }
  if (status === "done" || status === "completed" || status === "success") {
    const images = (reply && reply.images) || [];
    if (!images.length || !images[0]) {
      throw new Error("服务说作业完成了，但 images 是空的——期望 {\"status\":\"done\",\"images\":[\"<base64>\"]}");
    }
    return { done: true, image: String(images[0]), info: reply.info || null };
  }
  // 还在跑。**进度拿不到就不给**：一个编出来的进度条比没有进度条更糟——用户会
  // 照着它估时间，而它和真实进展毫无关系。
  const out = { done: false };
  if (reply && typeof reply.progress === "number") {
    out.progress = clamp(reply.progress, 0, 1);
  }
  if (reply && reply.note) {
    out.note = clip(reply.note, 120);
  }
  return out;
}

function httpJobCancel(params, remoteId) {
  // 尽力而为：取消失败不该再抛一个错盖住用户真正在意的那件事（他要的是停下来）。
  try {
    requestJSON(params.endpoint, "/jobs/" + encodeURIComponent(remoteId) + "/cancel", "POST", {});
  } catch (error) {
    vantaloom.log("warn", "取消远端作业失败（作业可能还在服务那边跑）：" + String(error && error.message ? error.message : error));
  }
}

// requestJSON 打一次请求并解析 JSON。
//
// **每一条失败路径都要说得出「是哪一步、对着谁、怎么办」**：一个没起服务的用户
// 拿到「fetch 失败」四个字是没法自救的，而这恰恰是最常见的那种失败。
function requestJSON(endpoint, path, method, body) {
  const base = String(endpoint || "").replace(/\/+$/, "");
  if (!base) {
    throw new Error("没有填服务地址（endpoint）。");
  }
  const url = base + path;
  let response;
  try {
    const options = { method: method };
    if (body !== null && body !== undefined) {
      options.headers = { "content-type": "application/json" };
      options.body = JSON.stringify(body);
    }
    response = vantaloom.fetch(url, options);
  } catch (error) {
    const detail = String(error && error.message ? error.message : error);
    throw new Error(
      "连不上推理服务 " + url + "：" + detail + "\n" +
        "排查顺序：① 服务真的起来了吗（先用「探一下服务」节点点一下）；" +
        "② 地址与端口对不对；③ 它必须监听在**回环**上——这个插件的网络白名单里只有 " +
        "127.0.0.1 与 localhost，写别的主机会被宿主直接拒绝。",
    );
  }
  if (response.status < 200 || response.status >= 300) {
    throw new Error(
      "推理服务 " + url + " 返回 " + response.status + "：" + clip(response.body, 400) +
        "\n（这一步宿主已经把请求送到了，问题在服务那侧——多半是路径或请求体形状不对。）",
    );
  }
  try {
    return JSON.parse(response.body);
  } catch (error) {
    throw new Error(
      "推理服务 " + url + " 回的不是 JSON：" + clip(response.body, 300) +
        "\n（图片必须以 base64 放在 JSON 字段里回来；宿主的 fetch 把响应体当字符串交给插件，裸字节会在 UTF-8 解码时损坏。）",
    );
  }
}

// ── 参数与输入的归一 ────────────────────────────────────────────────────────
//
// 宿主已经校验过类型/范围/必填并补齐了默认值，所以这里**不重复校验**——再写一遍
// 就是两把尺，早晚会出现「设置里存得下、跑起来被拒」。这里只做一件宿主管不着的
// 事：把可选参数缺席时的形状统一掉。
function readParams(raw) {
  const params = raw || {};
  return {
    backend: params.backend,
    endpoint: params.endpoint,
    prompt: params.prompt,
    negative: params.negative || "",
    steps: Math.round(params.steps),
    cfg: params.cfg,
    seed: Math.round(params.seed),
    sampler: params.sampler,
    tile: !!params.tile,
  };
}

// readRefs 取 ref 口上的图。`max: 4` 声明的是**入边上限**，宿主已经按它拒过超额，
// 所以这里数组长度天然 ≤ 4。
function readRefs(inputs) {
  const out = [];
  const list = inputs || [];
  for (let i = 0; i < list.length; i++) {
    if (list[i] && list[i].port === "ref") {
      out.push(list[i]);
    }
  }
  return out;
}

// ── 节点一：txt2img（长任务，三段式）───────────────────────────────────────

vantaloom.canvasNode("txt2img", {
  // start：**把活派出去，立刻返回**。这里唯一被允许的耗时是「提交」那一次往返。
  start(input, ctx) {
    const params = readParams(input.params);
    const refs = readRefs(input.inputs);
    const job = {
      params: params,
      refs: refs,
      startedAt: Date.now(),
      canceled: false,
    };
    if (params.backend === "demo") {
      job.kind = "demo";
      job.durationMs = demoDuration(params.steps);
    } else {
      job.kind = "http";
      job.remoteId = httpJobStart(params, refs);
    }
    const id = newJobId();
    jobs[id] = job;
    vantaloom.log("info", "画布节点 txt2img 起了一次作业 " + id + "（后端 " + job.kind + "，" + refs.length + " 张参考图）");
    // 长任务**必须**回句柄：没有它，宿主既查不了进度也取消不了。
    return { job: id };
  },

  // poll：问一句进度，**立刻返回**。宿主按固定间隔来问，等待发生在它那侧。
  poll(job, ctx) {
    const record = takeJob(job);
    if (record.kind === "demo") {
      const elapsed = Date.now() - record.startedAt;
      if (elapsed < record.durationMs) {
        const ratio = elapsed / record.durationMs;
        const step = Math.max(1, Math.round(ratio * record.params.steps));
        return {
          status: "running",
          progress: ratio,
          note: "正在采样 " + step + "/" + record.params.steps,
        };
      }
      const image = demoImage(record.params, record.refs);
      delete jobs[job];
      return doneReply(record, image, { backend: "demo" });
    }

    const polled = httpJobPoll(record.params, record.remoteId);
    if (!polled.done) {
      // 只有服务真的给了进度才带上 progress/note——宁可没有进度条，也不编一个。
      const running = { status: "running" };
      if (polled.progress !== undefined) running.progress = polled.progress;
      if (polled.note) running.note = polled.note;
      return running;
    }
    delete jobs[job];
    return doneReply(record, polled.image, { backend: "http-job", info: polled.info });
  },

  // cancel：可选，且是**尽力而为**——宿主已经把这次运行标成取消了，这里只负责
  // 让外面那份活也停下（不停的话，GPU 上那块显存就一直没人放）。
  cancel(job, ctx) {
    const record = jobs[job];
    if (!record) return {};
    record.canceled = true;
    delete jobs[job];
    if (record.kind === "http") {
      httpJobCancel(record.params, record.remoteId);
    }
    vantaloom.log("info", "画布节点 txt2img 取消了作业 " + job);
    return {};
  },
});

// doneReply 组一次完成应答：图片走 image 口，参数回执走 json 口。
//
// 两个口一起回是刻意的示范：**图片字节永远不进画布文档**（宿主写进资产库，文档里
// 只留 assetId），而「这张图是用什么参数出的」这种小结构走 json 口内联返回——
// 下游节点可以接着用，用户也能在节点上直接看到。
function doneReply(record, imageBase64, extra) {
  const meta = {
    prompt: record.params.prompt,
    negative: record.params.negative,
    steps: record.params.steps,
    cfg: record.params.cfg,
    seed: record.params.seed,
    sampler: record.params.sampler,
    tile: record.params.tile,
    refs: record.refs.length,
    elapsedMs: Date.now() - record.startedAt,
  };
  if (extra) {
    meta.backend = extra.backend;
    if (extra.info) meta.info = extra.info;
  }
  return {
    status: "done",
    outputs: [
      // mimeType 要说准：宿主按它决定资产落成什么扩展名，白名单之外一律拒绝。
      { port: "image", kind: "image", mimeType: record.kind === "demo" ? "image/svg+xml" : "image/png", base64: imageBase64 },
      { port: "meta", kind: "json", json: meta },
    ],
  };
}

// ── 节点二：probe（同步，一次 run 出结果）──────────────────────────────────
//
// 同步节点的形状：注册一个函数（而不是 {start, poll}），清单里也**不写**
// longRunning。宿主按清单决定发 run 还是 start/poll，两边对不上是装载期硬拒。
vantaloom.canvasNode("probe", (input, ctx) => {
  const endpoint = String((input.params && input.params.endpoint) || "").replace(/\/+$/, "");
  const path = String((input.params && input.params.path) || "/");
  const url = endpoint + (path.charAt(0) === "/" ? path : "/" + path);
  const started = Date.now();
  let response;
  try {
    response = vantaloom.fetch(url, { method: "GET" });
  } catch (error) {
    // 探测节点的**产物就是诊断结论**，所以这里不抛错——抛错的话节点变红、
    // 文字进的是错误条，而用户想要的正是把这段话接到下游或者留在画布上。
    return {
      outputs: [
        {
          port: "report",
          kind: "text",
          text:
            "✗ 连不上 " + url + "\n" +
            String(error && error.message ? error.message : error) + "\n\n" +
            "常见原因：\n" +
            "· 服务没起来（先在终端里把它跑起来）\n" +
            "· 端口不对\n" +
            "· 服务监听在 0.0.0.0 之外的地址；这个插件的网络白名单里只有 127.0.0.1 与 localhost\n" +
            "· 服务需要鉴权头——那要改插件代码，示例里没有带任何凭证",
        },
      ],
    };
  }
  const elapsed = Date.now() - started;
  return {
    outputs: [
      {
        port: "report",
        kind: "text",
        text:
          (response.status >= 200 && response.status < 300 ? "✓ " : "△ ") +
          url + " 返回 " + response.status + "（" + elapsed + "ms）\n\n" +
          clip(response.body, 1200),
      },
    ],
  };
});
