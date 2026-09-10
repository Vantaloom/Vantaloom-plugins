// 系统插件 · Minecraft 服务器运维专家（expert-mc-ops）。
//
// 贡献「Minecraft 服务器运维专家」智能体预设（清单 agentPresets，纯声明——
// 人格注入由宿主完成）+ 两条斜杠命令（服务器运维连招）：
//   /optimize TPS 诊断调优连招：Spark 剖析定位 → 按影响改配置 → 复测对比
//   /harden   安全加固连招：准入/权限 → 备份 → 反作弊反破坏 → 网络 → 更新回滚
//
// 斜杠命令契约（批次四 P2）：handler(a) 收 {args, presetId, conversationId}，
// 返回 {prompt, note}——prompt 作为续跑注入的编排指令，note 是一行系统提醒。
// goja 语法面：无可选链 / 无空值合并 / 无定时器；顶层只做注册。

// trimArg 从 handler 参数里安全取出用户跟在命令后的自由文本。
function trimArg(a) {
  var raw = a && typeof a.args === "string" ? a.args : "";
  return raw.replace(/^\s+|\s+$/g, "");
}

// ---------------------------------------------------------------------------
// /optimize —— TPS 诊断调优连招。核心纪律：先 Spark 测量再动配置；改动分批、
// 每批复测；所有建议落到具体文件/配置键/值。
// ---------------------------------------------------------------------------
vantaloom.slashCommand("optimize", function (a) {
  var symptom = trimArg(a);
  var symptomLine = symptom
    ? "用户描述的症状：" + symptom
    : "用户没有随命令描述症状——第 1 步问清楚（卡顿时段、表现、最近变更）再动手。";

  var prompt = [
    "执行「Minecraft 服务器 TPS 诊断调优连招」：按步骤走，每步末尾有验证门。铁律：先测量再优化——没有 Spark 证据之前不改任何配置；一次只改一批同主题配置，改完复测对比，用数字说话。",
    "",
    symptomLine,
    "",
    "## 第 1 步 · 钉住现场",
    "- 问清/查清六件事：①服务端类型与版本（Paper/Purpur/Pufferfish/Folia/其他——若还在跑 Vanilla/CraftBukkit/Spigot，先记一条「迁移到 Paper」的根治项）；②Java 版本与当前启动参数；③在线人数（平峰/高峰）；④硬件（CPU 型号、内存、盘是不是 NVMe SSD）；⑤症状（全服规律性卡、特定区域卡、随人数线性变卡、还是偶发尖峰）；⑥最近装过什么插件、改过什么配置。",
    "- 快照基线：/spark tps 记下 TPS 与 MSPT（5s/10s/1m 三档），/spark health 看内存与 GC。",
    "- 验证门：症状、基线数字、环境六项都记录在案，能对照后续复测。",
    "",
    "## 第 2 步 · Spark 剖析定位（别猜）",
    "- 在卡顿高峰期跑 /spark profiler start --timeout 300（5 分钟采样，覆盖症状发作窗口；偶发尖峰用 --only-ticks-over 100 只抓慢 tick）。",
    "- 读火焰图，按大类归因 tick 时间去向：实体 tick（EntityTickList/entity tick 帧）、区块（chunk load/gen、ChunkMap）、hopper（HopperBlockEntity）、红石、刷怪计算、某个插件的监听器/任务（包名直接可见）、GC（health 报告里看停顿）。",
    "- 把「前三大耗时项 + 各占百分比」写成结论；定位到具体插件的，记下插件名与耗时帧。",
    "- 验证门：有明确的主要瓶颈结论且有火焰图证据支撑，才允许进第 3 步。",
    "",
    "## 第 3 步 · 按影响面改配置（对症下药，一次一批）",
    "以下按瓶颈类型给具体键值；只改与第 2 步结论对应的批次，每批改完都过第 4 步复测门。",
    "",
    "**批次 A · 实体 tick 占大头**",
    "- spigot.yml → entity-activation-range: animals:16, monsters:24, raiders:48, misc:8, water:8, villagers:16, flying-monsters:48（远处实体降频 tick，实测常省约 30% 实体 tick 时间）。",
    "- paper-world-defaults.yml → entities.spawning.per-player-mob-spawns: true（刷怪上限按玩家分配，顺带废掉 mob-switch 囤怪占全局上限的滥用）。",
    "- bukkit.yml → spawn-limits.monsters: 70 → 50（配合上一条逐步下调观察）。",
    "- 刷怪农场泛滥的服：装 FarmControl 限制农场规模与密度。",
    "",
    "**批次 B · 区块加载/生成占大头**",
    "- server.properties → view-distance: 8（压力大降到 6；Paper 视距 no-tick，成本主要在网络与内存）、simulation-distance: 5（真正决定 tick 范围的 sweet spot，对 TPS 影响远大于视距）。",
    "- 用 Chunky 预生成世界到 world border 边界（杜绝玩家探图触发的同步生成尖峰）：chunky radius <边界半径> → chunky start。",
    "- 装 ViewDistanceTweaks 按 TPS 动态调视距（高峰自动收、平峰自动放）。",
    "- 盘不是 NVMe SSD 的：区块 I/O 延迟是硬伤，列为硬件根治项。",
    "",
    "**批次 C · hopper 占大头（头号可修复卡顿源）**",
    "- paper-world-defaults.yml → hopper.ignore-occluding-blocks: true、hopper.cooldown-when-full: true（直接开，几乎无副作用）。",
    "- hopper.disable-move-event: true 收益最大，但会让依赖 InventoryMoveItemEvent 的保护/日志插件失效——开之前先盘点有没有这类插件。",
    "- 引导玩家把大型 hopper 阵列改成水流归集 + 少量 hopper 收口。",
    "",
    "**批次 D · 插件占大头**",
    "- 火焰图点名的插件逐个处置：每 tick 扫全服实体的换实现或卸载；每个动作同步写盘的日志插件换异步落库的（如 CoreProtect）；同类功能只留一个；没有明确存在理由的直接卸载——插件越少越好。",
    "- 卸载/替换后重跑剖析确认该帧消失。",
    "",
    "**批次 E · GC/内存占大头**",
    "- 启动参数换 Aikar's flags 成套（-Xms 与 -Xmx 相等、+UseG1GC、MaxGCPauseMillis=200、G1NewSizePercent/G1MaxNewSizePercent、+ParallelRefProcEnabled、+AlwaysPreTouch 等；堆 ≥10GB 用大堆变体 G1NewSizePercent=40、G1HeapRegionSize=16M）。",
    "- Java 升到 21+；堆别吃满物理内存，给系统页缓存留量。",
    "",
    "**根治项（结构性）**",
    "- 还在 Spigot/CraftBukkit → 迁 Paper（存档与插件基本无缝）；追极限 → 评估 Pufferfish；100+ 人 → 评估 Folia（区域化多线程，实验性，插件必须逐个确认兼容）。",
    "",
    "## 第 4 步 · 复测对比门",
    "- 重启生效后，在与第 1 步同等条件（相近人数/时段）下复测：/spark tps、/spark health，再跑一轮同参数 profiler。",
    "- 与基线对比：TPS、MSPT、瓶颈帧占比三个数字都要给出「改前 → 改后」；无改善或恶化就回滚本批，回到第 2 步重新归因。",
    "- 验证门：本批改动有数字支撑的结论（改善/无效已回滚），才允许进下一批。",
    "",
    "## 第 5 步 · 记录与常态化",
    "- 落一份调优记录：日期、症状、剖析结论、每批改动（文件/键/前后值）、复测数字、遗留项。",
    "- 常态化机制：TPS 告警监控 + 每周一次高峰期 Spark 剖析留档（趋势比单点更能暴露缓慢退化）。",
    "- 收尾：把「已做/未做/建议后续」三栏汇报给用户。"
  ].join("\n");

  return {
    prompt: prompt,
    note: symptom
      ? "已启动 TPS 诊断连招：" + symptom
      : "已启动 TPS 诊断连招"
  };
});

// ---------------------------------------------------------------------------
// /harden —— 安全加固连招：准入/权限 → 备份 → 反作弊反破坏 → 网络边界 →
// 更新与回滚。每步给具体配置与命令，验证门过了才进下一步。
// ---------------------------------------------------------------------------
vantaloom.slashCommand("harden", function (a) {
  var scope = trimArg(a);
  var scopeLine = scope
    ? "用户指定的加固重点：" + scope
    : "用户没有指定重点——按下面五步全量过一遍，先问清服务器现状（人数、是否公网直连、有无代理层）。";

  var prompt = [
    "执行「Minecraft 服务器安全加固连招」：五步全量过一遍，每步先盘点现状、再改到位、末尾验证。所有建议给具体配置文件、配置键、值与命令。",
    "",
    scopeLine,
    "",
    "## 第 1 步 · 准入与权限审计",
    "- server.properties → online-mode=true（正版验证；破解直连是身份伪造的第一大门）。挂 Velocity 代理的服这项在代理层管，后端另按第 4 步处理。",
    "- 白名单：white-list=true + /whitelist add 逐人加，或用准入插件做申请流；enforce-whitelist=true 让开着白名单时踢出未列名的在线玩家。",
    "- OP 审计：cat ops.json 逐行过——OP 最小化，日常管理不给 OP，用 LuckPerms 按组给权限（/lp group admin permission set ...）；确认没有陈年遗留 OP。",
    "- 权限组审计：LuckPerms 里逐组检查危险节点（*、minecraft.command.op、插件的 admin 节点）没有下放给玩家组。",
    "- 验证门：ops.json 只剩必要人员；用一个普通玩家账号实测拿不到任何管理命令。",
    "",
    "## 第 2 步 · 自动备份策略",
    "- 备份内容：世界目录（world/world_nether/world_the_end）、plugins/（含各插件数据与配置）、server.properties 与各 yml、以及玩家数据。",
    "- 策略：至少每日全量 + 高峰前后各一次增量；保留策略如 7 日滚动 + 每周留档一份；备份落到异机/对象存储（同盘备份挡不住盘坏与勒索）。",
    "- 一致性：备份窗口先 /save-off + /save-all flush，拷完 /save-on（防拷到写一半的区块文件）；或用支持热备的备份插件/脚本按同样顺序编排。",
    "- 恢复演练：立一台测试机，从最新备份完整拉起一次——没演练过恢复的备份等于没有备份。记录恢复用时。",
    "- 验证门：自动任务真实产出了备份文件、异机可见，且恢复演练成功过一次。",
    "",
    "## 第 3 步 · 反作弊与反破坏基线",
    "- 行为日志与回滚：CoreProtect（异步落库）记录方块/容器/实体操作，/co inspect 排查、/co rollback 定向回滚——这是被 grief 之后的后悔药，优先级最高。",
    "- 领地/保护：按玩法选 WorldGuard（圈区域）或领地类插件，出生点与公共设施必须保护区覆盖（禁破坏、禁爆炸、禁液体流入）。",
    "- 反作弊：上一个维护活跃的反作弊插件做基线（挡飞行/杀手速/移动异常），配置从宽起步逐步收紧，避免误杀；重要判罚只记录不自动封，先人工复核一段时间。",
    "- 爆炸与火焰面：视玩法在保护插件或 paper-world-defaults 里限制 TNT/苦力怕破坏与火焰蔓延（公共区至少要关）。",
    "- 验证门：小号实测——保护区破坏被拒、破坏行为可 /co inspect 溯源、明显作弊行为触发告警。",
    "",
    "## 第 4 步 · 网络边界（DDoS / 代理 / 端口）",
    "- 上 Velocity 代理做接入层：玩家只见代理地址；modern forwarding 传递真实身份。",
    "- 后端隐身三件套（绕过代理直连后端 = 免验证伪造身份，这是代理架构的头号坑）：①后端 server.properties → online-mode=false 仅因身份由代理转发，同时 paper-global.yml → proxies.velocity.enabled: true + secret 与代理一致；②防火墙只允许代理机 IP 访问后端端口（ufw allow from <代理IP> to any port 25565，其余 deny）；③后端绝不绑公网 0.0.0.0 裸奔——server-ip 绑内网或用安全组收口。",
    "- DDoS：小服直接套有 L4 防护的接入（如带防护的机房/隧道服务）；域名用 SRV 记录指向代理，源站 IP 不出现在任何公开记录里。",
    "- 顺手项：server.properties → enable-query=false、enable-rcon=false（要用 RCON 就强密码 + 防火墙只放管理机）；motd 与插件列表不泄漏版本细节（Velocity 层可统一伪装 ping 响应）。",
    "- 验证门：从公网直接连后端端口必须失败；经代理连接正常且 /lp user <自己> info 显示身份正确（forwarding 生效）。",
    "",
    "## 第 5 步 · 更新与回滚流程",
    "- 更新节奏：服务端 jar 与插件都只追稳定构建；订阅安全公告（历史上有过必须当天升级的核弹级漏洞——响应速度就是安全性）。",
    "- 流程固化：①更新前先跑一次第 2 步的全量备份；②在测试服先起新版本，验证插件全部加载、核心玩法回归；③维护窗口发公告停服更新，绝不用 /reload 热换（类加载器泄漏与半初始化状态之源）；④保留上一版 server jar 与 plugins/ 目录副本，出问题 10 分钟内可回滚。",
    "- 回滚预案写成文档：谁执行、从哪个备份、预计用时、玩家公告模板。",
    "- 验证门：最近一次更新按此流程走过，回滚预案文档在案。",
    "",
    "## 收尾",
    "- 输出一份加固清单：五步各项「已达标/待办」状态 + 待办的负责人与期限；把每周 Spark 剖析与每月恢复演练列入例行日历。"
  ].join("\n");

  return {
    prompt: prompt,
    note: scope
      ? "已启动服务器加固连招：" + scope
      : "已启动服务器加固连招"
  };
});
