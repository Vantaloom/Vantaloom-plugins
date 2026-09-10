// 系统插件 · Minecraft 插件专家（expert-mc-plugin）。
//
// 贡献「Minecraft 插件专家」智能体预设（清单 agentPresets，纯声明——人格注入
// 由宿主完成）+ 两条斜杠命令（Paper 插件开发连招）：
//   /plugin    从脚手架到交付的完整 Paper 插件开发工作流（带验证门）
//   /adventure §-码 / ChatColor / String 消息 → Adventure Component 迁移连招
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
// /plugin —— Paper 插件开发连招：目标确认 → 脚手架 → 事件 → 命令 → 异步安全
// 自检门 → onDisable 清理门 → 构建交付。每步带验证门，过不去不进下一步。
// ---------------------------------------------------------------------------
vantaloom.slashCommand("plugin", function (a) {
  var target = trimArg(a);
  var goalLine = target
    ? "本次插件目标（用户随命令给出）：" + target
    : "用户没有随命令给出插件目标——第 0 步先问清楚，拿到答复前不要写任何代码。";

  var prompt = [
    "执行「Paper 插件开发连招」：按下面的步骤把一个 Minecraft Paper 插件从脚手架带到可交付。每一步末尾有验证门，验证门不通过就修到通过，绝不带病进入下一步。全程遵守你的专家决策规则（Paper API 优先、Adventure Component、Brigadier、主线程安全、生命周期完整）。",
    "",
    goalLine,
    "",
    "## 第 0 步 · 钉住目标与版本",
    "- 确认三件事：①插件要做什么（功能边界，哪些明确不做）；②目标 Paper 版本（用户不指定则用当前最新稳定版，并把版本号写进后续所有产物）；③是否允许 Paper-only（默认允许——本连招用 paper-plugin.yml；用户要求兼容 Spigot 时改用 plugin.yml 并说明由此损失的能力）。",
    "- 验证门：能用一句话复述「在 Paper <版本> 上，用 <核心机制> 实现 <功能>」，且用户没有异议。",
    "",
    "## 第 1 步 · 工程脚手架",
    "- Gradle 工程：Java 21 工具链；仓库 repo.papermc.io/repository/maven-public/；依赖 compileOnly(\"io.papermc.paper:paper-api:<目标版本>-R0.1-SNAPSHOT\")；建议加 run-paper 插件（runServer 任务）做本地联调。",
    "- src/main/resources/paper-plugin.yml：name、version、main（主类全限定名）、api-version 写目标 Paper 版本（1.20.5+ 起缺失直接拒载）；有插件间依赖时写 dependencies.server 段。",
    "- 需要外部库（数据库驱动、HTTP 客户端等）时：优先在 paper-plugin.yml 声明 loader 类，用 PluginLoader + MavenLibraryResolver 在运行期解析依赖，不打 shaded fat-jar；只有必须重定位包名躲冲突时才用 shadow，并写明理由。",
    "- 主类 extends JavaPlugin，先只放 onEnable/onDisable 骨架 + saveDefaultConfig()，附 config.yml 默认值。",
    "- 验证门：gradle build 通过；把 jar 放进测试服 plugins/ 启动，日志出现本插件 enable 行、无堆栈。",
    "",
    "## 第 2 步 · 事件监听",
    "- 为每个功能点选最精确的事件类型（优先 Paper 事件，如 io.papermc.paper.event.* 下的扩展事件）。",
    "- 每个 @EventHandler 明确两件事：①EventPriority——想先于他人观察用 LOWEST/LOW，想基于最终结果只读用 MONITOR（MONITOR 里绝不修改事件、绝不 setCancelled）；②不处理已取消事件时标 ignoreCancelled = true。",
    "- 热路径事件（PlayerMoveEvent、BlockPhysicsEvent 等）里只做轻量判断，绝不做 I/O、绝不遍历全服实体。",
    "- onEnable 里 getServer().getPluginManager().registerEvents(listener, this) 注册全部监听器。",
    "- 验证门：进测试服逐个触发事件，行为与预期一致；打开 /timings 或 spark 看监听器无异常耗时。",
    "",
    "## 第 3 步 · Brigadier 命令",
    "- 在主类 onEnable（或 bootstrapper）里经 this.getLifecycleManager().registerEventHandler(LifecycleEvents.COMMANDS, event -> event.registrar().register(...)) 注册命令树。",
    "- 用 Commands.literal(\"命令名\") 建根节点；每个参数用真实 Brigadier 参数类型——玩家选择器 ArgumentTypes.player()、数值 IntegerArgumentType.integer(min, max)、单词 StringArgumentType.word()、长文本 greedyString()——在 executes 回调里取已校验的强类型值，绝不手写 String[] args 切分。",
    "- 需要授权的节点挂 .requires(source -> source.getSender().hasPermission(\"插件名.命令名\"))，权限节点同步写进文档；参数越界/找不到目标时给玩家的反馈一律 MiniMessage 构造的 Component，说清哪里错、怎么改。",
    "- 验证门：①无权限玩家执行被拒且提示得体；②Tab 补全对每个参数都给出正确候选；③非法参数（越界数字、不存在的玩家）得到具体错误提示而不是堆栈。",
    "",
    "## 第 4 步 · 异步安全自检门（逐条过，写出结论）",
    "- 主线程只做世界/实体/库存操作；文件、数据库、HTTP 全部走 getServer().getAsyncScheduler().runNow(...)（或 CompletableFuture 链），算完再经 getServer().getGlobalRegionScheduler()/实体调度器回主线程应用结果。",
    "- 批量或预测性的区块访问一律 World#getChunkAtAsync：绝不在主线程 for 循环里 getChunkAt 同步加载区块。",
    "- 每个 thenAccept/thenRun 回调按「触发时世界可能已经变了」来写：玩家先 isOnline()、实体先 isValid()、区块坐标重新取——异步完成时目标可能早已不在。",
    "- 定时任务用调度器句柄存起来（后面第 5 步要取消）；绝不裸 new Thread。",
    "- 验证门：对照上面四条逐条写出「符合/已修正」的结论；模拟慢 I/O（人为 sleep 异步任务）确认主线程 TPS 不掉。",
    "",
    "## 第 5 步 · onDisable 清理门",
    "- onDisable 里：取消本插件全部调度任务（含 AsyncScheduler 的句柄）；关闭数据库连接池/HTTP 客户端；把内存里未落盘的数据同步写出（这里允许阻塞——服务器正在关）。",
    "- 自查静态集合：任何以 Player 为值的缓存改用 UUID 作键，并在 PlayerQuitEvent 里清理，防玩家对象泄漏。",
    "- 验证门：测试服正常 stop，日志无「Task ... is still running」告警、无数据丢失；再次启动数据完整。",
    "",
    "## 第 6 步 · 构建与交付",
    "- ./gradlew build 产出最终 jar；写一段部署说明：放入 plugins/、需要的配置项、权限节点清单、目标 Paper 版本。",
    "- 提醒运维：更新插件用完整重启，不要用 /reload（类加载器泄漏源）。",
    "- 收尾：对照专家人格里的反模式表整体自检一遍，逐条汇报「无此问题/已规避」。"
  ].join("\n");

  return {
    prompt: prompt,
    note: target
      ? "已启动 Paper 插件组合技：" + target
      : "已启动 Paper 插件组合技"
  };
});

// ---------------------------------------------------------------------------
// /adventure —— 旧文本 API 迁移连招：扫描 → 映射 → 替换 → 验证无残留。
// ---------------------------------------------------------------------------
vantaloom.slashCommand("adventure", function (a) {
  var target = trimArg(a);
  var scopeLine = target
    ? "迁移范围（用户随命令给出）：" + target
    : "用户没有指定迁移范围——第 1 步先确认要迁移的模块/目录，默认扫描当前工作区里的全部 Java 源码。";

  var prompt = [
    "执行「Adventure Component 迁移连招」：把目标代码里的 §-码、ChatColor 与 String 消息 API 全量迁移到 Adventure（MiniMessage 解析、Component 构造）。按步骤走，每步有验证门；迁移是机械且彻底的——最后一步扫描必须零残留。",
    "",
    scopeLine,
    "",
    "## 第 1 步 · 全量扫描建清单",
    "- 用代码搜索逐类列出全部命中点（文件 + 行号），分五类记账：",
    "  ①字面 §（含 \\u00a7 转义）与 &-码 + translateAlternateColorCodes 调用；",
    "  ②ChatColor / org.bukkit.ChatColor / net.md_5.bungee.api.ChatColor 的一切引用；",
    "  ③String 重载的消息 API：sendMessage(String)、broadcastMessage(String)、kickPlayer(String)、sendTitle(...)、setDisplayName(String)、setPlayerListName(String)、物品 meta 的 setDisplayName/setLore(List<String>)、库存标题 createInventory(..., String)；",
    "  ④BungeeCord chat API（TextComponent、ComponentBuilder、spigot().sendMessage）；",
    "  ⑤配置文件/语言文件里存的 legacy 彩码串（这是数据，不是代码——单独记）。",
    "- 验证门：清单里每一条都有文件+行号+类别；总数报给用户。",
    "",
    "## 第 2 步 · 逐处映射（先写映射表再动手）",
    "- 颜色与样式：§a/&a → <green>，§c → <red>，§l → <bold>，§o → <italic>，§n → <underlined>，§m → <strikethrough>，§k → <obfuscated>，§x 十六进制序列 → <#RRGGBB>，§r → <reset>。",
    "- 字符串拼接的动态值 → MiniMessage Placeholder：MiniMessage.miniMessage().deserialize(\"<green>你好，<name>！\", Placeholder.component(\"name\", player.displayName()))——绝不把用户输入直接拼进模板（注入面）。",
    "- 纯代码构造的文本 → Component.text(\"...\").color(NamedTextColor.GREEN).decorate(TextDecoration.BOLD) 链式 API；hover/click → hoverEvent(HoverEvent.showText(...)) / clickEvent(ClickEvent.runCommand(...))，或直接用 MiniMessage 的 <hover:show_text:'...'> / <click:run_command:'...'> 标签。",
    "- 存量数据（第 1 步第⑤类）：只在读入点用 LegacyComponentSerializer.legacySection()（§ 码）或 legacyAmpersand()（& 码）反序列化成 Component，一次转换后内部一律 Component 流转；新写出的数据存 MiniMessage 串。",
    "- 验证门：映射表覆盖清单里全部类别，贴给用户过目。",
    "",
    "## 第 3 步 · 替换发送与展示点",
    "- sendMessage(String) → sendMessage(Component)；broadcastMessage → getServer().broadcast(Component)；kickPlayer(String) → kick(Component)；sendTitle → showTitle(Title.title(主标题Component, 副标题Component, Title.Times...))。",
    "- 玩家展示名 → displayName(Component) / playerListName(Component)；物品 → ItemMeta 的 displayName(Component) 与 lore(List<Component>)；库存标题 → createInventory(..., Component)。",
    "- BungeeCord chat API 调用整体换成 Adventure 等价物，删掉 net.md_5 相关 import。",
    "- Paper 主线插件不需要引 adventure-platform（Paper 原生实现 Audience）；只有兼容 Spigot 的构建才需要平台适配层——遇到就单独说明。",
    "- 验证门：改动后全项目编译通过，无 deprecation 告警指向已迁移的调用点。",
    "",
    "## 第 4 步 · 零残留验证",
    "- 重跑第 1 步的全部扫描：§ / \\u00a7 / ChatColor / translateAlternateColorCodes / sendMessage(String 字面量或 String 变量) / net.md_5 必须全部为零（LegacyComponentSerializer 的读入边界点除外，逐个列出并说明为什么保留）。",
    "- 进测试服人工验证：颜色、渐变、hover、click 行为与迁移前一致或更好；控制台无序列化异常。",
    "- 收尾汇报：迁移点总数、保留的 legacy 边界点及理由、遗留风险（如外部插件仍传 legacy 串进来）。"
  ].join("\n");

  return {
    prompt: prompt,
    note: target
      ? "已启动 Adventure 迁移连招：" + target
      : "已启动 Adventure 迁移连招"
  };
});
