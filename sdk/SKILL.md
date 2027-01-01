---
name: vantaloom-plugin-development
description: Authoritative engineering specification for building, wiring, testing, and releasing Vantaloom v3 plugins — workbench UI (TypeScript/React) and backends in any language (Go, Rust, TypeScript/Bun/Node, Python). Use whenever creating or changing a plugin, extending or rearranging the workbench UI, or migrating a builtin to a standalone repo.
---

# Vantaloom 插件开发规范（持续维护）

> 本文件位于 `sdk/SKILL.md`，随协议、SDK 与发版流水线演进持续更新。所有内置插件（`builtin.*`）与独立公开仓插件（`Vantaloom/plugin-*`）均必须遵守以下硬性规则。

---

## 1. 仓库边界与独立发版原则

1. **一插件一独立仓**：独立拆出的插件放在各自仓库（如 `Vantaloom/plugin-web-search`、`Vantaloom/plugin-acp-*`、`Vantaloom/plugin-vmh`），**严禁把插件源码或构建工作流放进 `Vantaloom/Vantaloom-plugins`**（该仓只做纯注册/清单索引）。
2. **目录与插件 ID 不带语言后缀**：实现语言（Rust / Go / TS / Python）是内部细节，仓库名与 `plugin.json` 的 `id` 均不加 `-rs` / `-go` 等后缀。
3. **跨仓声明式组装**：独立仓由自己的 GitHub Actions 编译、签名并发布六个平台的 `.vtlx`（第 5 节）。随首装包安装的插件在主仓 `release/external-plugins.json` 登记仓库和标签，打包时直接取用它们的产物，不在主仓重新编译。
   **源码只有一份**：登记过的插件不许在主仓 `plugins/` 再放副本，边界检查和打包都会报错。源码运行的内核按同一份清单编译旁边检出的 Go 独立仓，Rust 插件使用清单固定标签的云端产物。
4. **独立语义化版本**：插件版本号由 `plugin.json` 独立维护，不随主产品 `VERSION` 变动，由用户在市场里单独更新。

---

## 2. 传输协议与语言/SDK 选择

### 2.1 轻量多语言协议（`loopback-http`，非 Go 插件首选）

`plugin.json` 声明：
```json
{
  "transport": "loopback-http",
  "command": ["./vantaloom-<safe-id>"]
}
```
> 注意：`command` 必须是 JSON **字符串数组**（`[]string`），不可写成单个字符串。

运行时硬性契约：
1. **监听**：仅绑定 `127.0.0.1:0`（系统分配临时端口）。
2. **首行握手**：启动就绪后立即向 `stdout` 输出单行 JSON 并 flush：
   ```json
   {"vtl_ready":true,"protocol":"vantaloom-plugin","transport":"loopback-http","addr":"127.0.0.1:<port>"}
   ```
3. **内部鉴权**：每个入站请求必须校验请求头 `X-Vantaloom-Internal-Token` 与环境变量 `VTL_INTERNAL_TOKEN` 严格一致，否则返回 HTTP `401`。
4. **父进程退出自清理**：监听 `stdin` EOF（内核退出时管道关闭），收到 EOF 后优雅退出，严禁残留孤儿进程。
5. **双编码对齐**：若服务对接现有 Protobuf/ConnectRPC，需同时支持 `application/json`（遵循 protojson 零值省略规则）与 `application/proto` 线缆格式。

`routes` 列出插件要接的路径前缀，用自己的服务名或 `/<插件 ID>/` 开头。Vantaloom 自己的路径和能力不能占用，别的插件在用的路径也不能占用，安装时直接拒绝。要整个替换另一个插件，就在 `provides` 里写上它提供的能力，后装的接替先装的，停用后先装的自动恢复。

### 2.2 官方 SDK 与语言选型指南

| 场景 | 推荐语言与 SDK | 实测体积 / 空转 RSS | 说明 |
|---|---|---|---|
| **很少改动、对体积和内存敏感** | **Rust**（`sdk/rust` 或零/轻依赖 crate） | ~0.3–2.6 MiB / 2–4.4 MiB | 只能在 GitHub Actions 编译和测试 |
| **默认选择** | **Go `sdk/go/pluginlite`**（仅需 `loopback-http`）或 `sdk/go/plugin`（需 Yamux/RawStream） | ~8–15 MiB / 8–16 MiB | 避免无必要引入 `wazero`、重型 CGO 或大依赖 |
| **轻量脚本/快速迭代工具** | **TS/JS（共享 Bun 运行时 + `sdk/ts/vantaloom-plugin.mjs`）** 或 **Python（`sdk/python/vantaloom_plugin.py`）** | 脚本 <5 KiB | **禁止**为每个插件做 `bun build --compile`（单文件 ~155 MiB） |

### 2.3 接口版本（`plugin.json` 的 `api`）

```json
{ "api": "1.1" }
```

- 写插件实际需要的最低接口版本。当前版本是 `sdk/go/pluginapi/version.go` 的 `Version`。它覆盖界面公开面、握手与宿主能力、proto。
- 主版本相同、底座的次版本不低于它，才能运行。底座另外支持上一个主版本的插件。没写按 `1.0` 处理。
- 同一主版本只增不删。`check:plugins` 核对界面公开面的名字和类型，`node scripts/proto.mjs compat` 核对协议，删改已发布的任何一项都会失败。
- 类型和同主版本里最近定稿的那一版比：现在的值要能当旧的用，事件参数和类型两边都要对得上，可选字段也不能少。确认不影响插件的改动写进 `packages/plugin-sdk/type-changes.json`，每条注明模块、名字、原因和从哪一版起。
- 对不上时，安装和更新会在动旧版之前拒绝；已经装着的插件不启动、不载入界面，并写明该更新哪一边。用户的开关不变，条件满足后自动恢复。
- `vantaloom start --safe` 和 `vantaloom restart --safe` 只运行 Vantaloom 自带的插件，用来停用或更新出问题的插件。正常重启后恢复。

---

### 2.4 更新时会发生什么

更新、回退和卸载走同一个过程：等插件空闲，停旧进程，换文件，启动新版，新版能应答第一个请求才算成功。启动即退出或 30 秒不应答，就整组退回上一版。期间的新请求排队，不会失败。插件要配合三件事：

- **干活时持有租约**。`env.AcquireLease(原因)` 表示有一轮对话、一条命令或一次审批正在进行，更新会等它结束。只是想常驻（监听端口、托盘图标、等定时器）用 `env.StayAwake(原因)`，更新不等它。用错的话，插件会一直显示“正在使用”而更新不了。直接调用 `/internal/kernel/lease` 的插件，常驻时传 `"resident": true`。
- **订阅按名字区分**。一直开着等消息的流，方法名写成 `Watch…` 或 `Stream…Events`，更新时直接断开，由调用方重连。其他请求和流都算在干活，更新会等它们答完。
- **随时可以被停掉**。没有租约、也没有请求在处理时，进程随时可能结束。需要保留的状态要落盘。新版改动数据格式前先备份，或保证上一版还能读。

用户的开关不受更新影响：开着的更新后还开着，关着的还关着，与新版的 `defaultEnabled` 无关。

### 2.5 依赖其他包

`plugin.json` 写 `"requires": {"<包或插件 ID>": "<最低版本>"}`。只写最低版本，不设上限：接口只增不删，更新的版本都能用。写错了或漏写了，用户会装上一个打不开的插件，所以离了谁就启动不了、界面挂不上，就把谁写上。

- **安装和更新**：缺少的、版本太低的、停用着的前置会先列给用户，同意后按先后顺序一起办好。市场里没有够新的版本时，下载前就报错。
- **启用**：连同它停用着的前置一起启用。**停用**：先列出离不开它的插件，同意后一起停用。
- **运行**：前置没装、版本太低或停用着，本插件不运行，并显示原因和「补齐」按钮；前置恢复后它自动恢复。
- **卸载**：还有别的包需要它时拒绝，并说明是谁。

`inject` 里的能力按同样的规则处理：提供它的插件停用着，也算前置没有满足。同一个领域包里的插件互相离不开时写 `inject`，不写 `requires`。可有可无的写 `optionalInject`，不影响启停。

### 2.6 领域包

同一领域的几个插件放在一个仓库，发一个包，一起安装、更新和回退，各自仍有开关。

```
plugin.json                    {"id": "official.files", "kind": "suite", "version": "1.0.0", "api": "1.1",
                                "plugins": ["builtin.workspace-files", "builtin.git-repos"]}
plugins/<插件 ID>/plugin.json   和单独的插件一样，不写 version 和 api，跟随包
plugins/<插件 ID>/web/…         该插件的界面
bin/<系统>-<架构>/<程序>         几个插件可以共用一个程序
```

仓库里另有源码：`main.go` 或 `cmd/<程序>`、`plugins/<插件 ID>/ui/`，几个插件共用的界面代码放在根目录的 `ui/`，用相对路径引用，各自打包一份。

- 插件清单写 `"program": "<程序名>"`，内核就启动包里的 `bin/<系统>-<架构>/<程序名>`。同一个程序按 `VTL_PLUGIN_ID` 判断自己是哪个插件，Go 用 `plugin.RunSuite(map[string]plugin.MountFunc{…})`。
- 从源码运行的内核直接加载旁边检出的领域包，改完代码重启内核即可，界面仍要先构建。
- 每个插件仍是单独的进程，一个崩溃不影响别的。
- 插件之间仍然只经内核通信，不能因为在同一个程序里就互相调用。
- 插件搬进领域包时 ID 不变，否则用户的开关和数据会丢。原来单独装的那份由领域包接手，不留旧文件。

包要改名、合并或拆分时，在根清单写 `replaces`。只有官方签名的包和本地开发版能写：

- `"replaces": ["official.old"]`：本包取代整个 `official.old`。装上后旧包和它的文件一起删掉，别人 `requires` 里写的旧名字由本包满足，旧包之后装不回来。
- `"replaces": ["builtin.git-repos"]`：从别的领域包接管这一个插件，两个包都留着。不写就会被拒绝，提示该插件属于哪个包。

取代整个包时，版本号要比旧包高，旧仓库从注册仓的 `sources.json` 删掉。装着旧包的用户会看到更新，点了就换成新包。

没有官方签名的包不能用 `official.`、`builtin.`、`core.`、`system.` 开头的 ID，领域包里的每个插件也一样，也不能接管别人已经装好的插件。

## 3. 插件界面

外部插件和内置插件用同一批模块、同一个实例，能做的事一样。**动手前先读 `sdk/web/SURFACE.md`**（主仓里是 `packages/plugin-sdk/SURFACE.md`）：它由源码生成，列出全部扩展点、服务、事件和可引用的模块。

### 3.1 目录与构建

```
plugin.json            "frontend": { "entry": "web/index.mjs", "css": "web/style.css" }
tsconfig.json          继承 SDK 的配置
ui/index.tsx           入口，导出 apply
web/                   构建产物
```

```json
{
  "extends": "../../Vantaloom-ui/sdk/web/tsconfig.json",
  "include": ["ui", "../../Vantaloom-ui/sdk/web/types/ambient.d.ts"]
}
```

```bash
# SDK 在 ../../Vantaloom-ui/sdk/web：CI 检出 plugin-sdk 分支就有；主仓里先运行 node scripts/plugin-web-sdk.mjs
npm install --prefix ../../Vantaloom-ui/sdk/web
node ../../Vantaloom-ui/sdk/web/node_modules/typescript/bin/tsc -p .
node ../../Vantaloom-ui/sdk/web/check.mjs            # 界面规范，在仓库根目录运行
node ../../Vantaloom-ui/sdk/web/build.mjs            # 加 --watch 持续构建
```

类型由源码生成，**构建前必须过一遍 `tsc`**。`check.mjs` 查样式令牌、菜单与提示气泡、浏览器自带的控件、中英文词典和漏翻的中文，确实要例外时在那一行写 `style-allow: 原因`（或 `hint-allow:`、`i18n-allow:`、`control-allow:`）。`frontend` 的两项固定照上面写，构建工具会核对。

- **图片、字体、wasm** 放在 `ui/` 里直接引用：`import cat from "./art/cat.webp"` 得到它的地址，文件随包发布。
- **自己的 npm 依赖**写在仓库根的 `package.json`，锁文件一起提交，打进自己的 `web/`。React、Cordis 和公开面里的模块由工作台提供，不要自己装。
- **单测**写成 `ui/**/*.test.ts`，用 Node 自带的测试运行：`node --import file:///<SDK>/test.mjs --test "ui/**/*.test.ts"`。公开面里不带界面代码的模块可以直接引用，带界面代码的在单测里会报错，要测的逻辑放进不引用它们的文件。

### 3.2 入口

```ts
import type { Context } from "cordis"      // cordis 只能引用 Context 和 Service

export const inject = ["conversations"]   // 要用的服务。缺一个就先不挂载，日志写明在等谁
export const provides = []                // 接替内置服务时写它的名字，停用后换回内置的
export function apply(ctx: Context) {}
```

- 登记的东西都挂在 `ctx` 上，插件停用、更新或卸载时自动撤下。自己加的监听、定时器和 DOM 用 `ctx.effect(() => () => 清理)` 收尾，不留全局状态。
- 更新时先载入新版再换下旧版。新版载入或 `apply` 失败，旧版继续用，原因写进日志。
- 更新后开着的标签留在原位，由新版按 `params` 接着画，所以 `params` 只放能变成 JSON 的东西，并认得上一版的写法。标签由插件按后端状态自己开出来的（终端、网页），登记种类时写 `reopensItself: true`。
- 调后端用 `ctx.backend.transport.client(服务)`，服务和消息从 `@vantaloom/contracts` 引入。后端用 `publish-topic` 推的消息用 `ctx.backend.subscribeTopic(主题, …)` 收，主题名带自己插件的名字。`KERNEL_TOPICS` 只有内核自己的两个。

### 3.3 改界面的四种办法

| 要做的事 | 写法 |
| --- | --- |
| 往列表里加一条（设置页、菜单项、对话流的一种行） | `ctx.ui.contribute(列表, 条目)`，同 id 取代先登记的 |
| 往插槽里放界面 | `ctx.ui.contributeSlot(插槽, 条目)` |
| 换掉或包住一整块 | `ctx.ui.override(缝, 组件)`、`ctx.ui.wrap(缝, 组件)` |
| 改别人登记的一条 | `ctx.ui.decorate(列表或插槽, 条目 id, (条目) => 新条目)` |

对话里每一轮由状态、过程、回复、产物几块组成，用 `FLOW_ROUND_LAYOUTS` 重排、去掉或插入。完整例子见 [`ts/examples/status-last`](ts/examples/status-last)：十行代码把「工作中」放到最后一句话下面。

**右键菜单（接口 1.3）**。在 `@vantaloom/plugin-sdk/plugins/shell/extension-points` 的 `SHELL_SLOTS.contextMenu` 登记 `ctx.ui.contributeSlot<ContextMenuExtensionProps>`。上下文类型从 `@vantaloom/ui/components/context-menu` 引入。用上下文的 `Item`（传 `onSelect`、图标和名称）和 `Separator`，不匹配时返回 `null`。按 `menuKind` 区分普通右键（`context`）、右键打开的下拉菜单（`dropdown`）和工作台兜底（`fallback`）。子菜单按前两种各自的组件渲染，兜底菜单只放普通操作。

- `ContextMenuContent` 自动接入一次，子菜单不会重复追加。菜单作者用 `menuTarget={{ kind: "插件名.位置", id, scope }}` 传递业务目标。旧菜单默认 `target.kind === "local"`。只传操作所需的公开字段。
- 侧栏文件夹用 `isSidebarFolderTarget(target)` 判断，再检查 `target.scope` 和 `target.id`。见 [在此文件夹新建会话](ts/examples/folder-conversation)。标签页为 `tabs.tab`，所属窗格为 `scope`。账号和外观分别为 `sidebar.account`、`appearance`。
- 侧栏会话是 `sidebar.conversation`（会话 ID、列表分组类型），工程是 `sidebar.project`。终端条目是 `terminal.session`（会话 ID、文件夹 ID），终端面板内是 `terminal.pane`。文件树条目是 `files.node`（节点 ID、根 ID）。左轨按钮是 `shell.rail-item`，已安装插件是 `extensions.installed`。括号内依次为 `id` 和 `scope`，使用前检查可选字段。
- 兜底目标为 `editable`、`selection` 或 `blank`。工作台保留输入框与选区的内容，空白处仅在有匹配操作时显示菜单。终端原生行为和直接执行动作的右键手势由原组件处理。

名称和说明（`label`、`title`、`description`、`searchPlaceholder`）写成函数 `() => t(NS, "键")`，切换语言时跟着变。自己定义扩展点时，这几项的类型用 `LabelText`，显示时用 `useTranslateLabel()`。

现有扩展点做不到时，向主仓提出增加扩展点。禁止查询或改写工作台的 DOM，禁止用样式覆盖别的插件。

几个常用的列表：

- **设置页** `settingsPagesList(SETTINGS_DIALOG_IDS.extensions)`：放在「定制与扩展」里。要放进「设置」左栏的，写 `requiresPin: true` 由用户自己钉过去，大多数人都用得上的再加 `pinnedByDefault: true`。设置页顶上可以选别的机器：服务只要有 `forNode(机器 id)`，页面里取到的就是那台机器的一份。只管本机的页面写 `scope: "user"`。
- **快捷键** `KEYBINDINGS`：给 `label` 的会列在设置的「快捷键」页，用户可以改键。按键写成 `Mod+K`（Windows 上是 Ctrl，Mac 上是 ⌘）、`Alt+Shift+\`、`F5`，字母、数字和符号直接写，其余写键位名（`ArrowUp`、`Delete`）。提示气泡和菜单里的键用 `useKeyLabel(动作 id)` 取，不要写死。
- **搜索框** `SEARCH_PROVIDERS`：`search(关键词, signal)` 可以直接返回结果，也可以返回 Promise。用户改了关键词，`signal` 会取消上一次。

### 3.4 引用模块

- 组件用 `@vantaloom/ui/components/*`，提示、菜单和文案用 `@vantaloom/plugin-sdk/shared/*`，别的插件用 `@vantaloom/plugin-sdk/plugins/<目录>/{api,extension-points,contract}`。React、cordis 和它们运行时都是工作台的那一份，不打进包。
- 契约、图标和其他 npm 包打进插件自己的包。大的部分用 `import()` 按需载入，构建工具会自动分块。
- 引用公开面之外的 `@vantaloom` 模块，构建直接报错。内置插件受同样限制（底座的插件除外）。
- 样式写 Tailwind 工具类和工作台的主题变量。工作台会把插件用到的工具类并进自己的样式表，不会互相覆盖。界面规范见主仓 `docs/ui-standards.md`，文案中英文都写。

### 3.5 给别的插件提供模块

能用扩展点、服务或事件说清楚的，不提供模块。确实要让别的插件直接引用代码（共用的组件、类型化的扩展点）时：

```
ui/modules/<目录>/<文件>.ts(x)      别人写 import { … } from "@vantaloom/plugin-sdk/plugins/<目录>/<文件>"
web/modules/、web/modules.json      构建产物，随包发布
```

- 只能具名导出，逐个写出名字，不写 `export *`。插件自己也从这里引用，两边拿到同一个实例，模块里的状态是共用的。
- 引用方要在 `plugin.json` 的 `requires` 写上提供模块的包。官方各包的模块，SDK 带着类型声明，名单在 `sdk/web/packages.json`，没写 `requires` 时构建直接报错。
- 同一个领域包里的插件互相引用时，写对方源文件的相对路径，比如 `../../builtin.machine-files/ui/modules/machine-files/api`。类型检查直接看源码，构建时换成运行时的那一份，不会打包两次。只能引用对方的 `ui/modules`，可以成环。
- 底座已经有的模块名以底座为准。两个插件提供同名模块，后装的装不上。
- 已发布的导出只增不删：别人按名字引用，少一个对方的界面就载入不了。打标签时和上一个版本比对，少了就停下。要换写法就加新名字，用到新名字的一方在 `requires` 里抬高最低版本。
- 插件停用后模块仍可引用，所以模块顶层不登记东西，登记都放在 `apply` 里。
- 这类插件更新、卸载或切换账号时，工作台会整页重新打开一次，免得新旧两份代码混用。没有必要就不要提供。

### 3.6 本地调试

在插件市场选择本机开发目录安装，改完重新构建再点重载。换回正式版时恢复原来的版本。

从开发目录装的插件有日志：进程打印的内容、启动和结束（连同没启动起来的原因）、页面里的报错，留最近 500 行。官方插件用 `KernelProcessService.GetPluginLog` 读取。装不上被退回的那次也留着，直到 Vantaloom 重启。

### 正式版错误日志（接口 1.5）

设置里的「错误日志」按目标机器与该机器的活动账号查阅。内核统一记录插件的 HTTP/RPC 失败、启动失败、异常退出，以及工作台归属到插件的界面异常。Go 插件注册 Connect 服务时使用 `env.HandlerOptions()`，由 SDK 补报 HTTP 200 流中的 RPC 终止错误。后台任务、子进程或返回正常响应后才出现的业务失败，在确认失败的分支调用 `env.ReportError("domain.operation", err)`。操作名用代码常量，取消不作为故障上报。

Rust、Python、TypeScript 的后端通过相同的内核代理自动采集普通 HTTP/RPC 失败。需要补报独立后台失败时调用本机 `KernelTransportService/ReportPluginError` 的 Connect JSON 接口，使用运行时的 `X-Vantaloom-Caller-Plugin` 和 `X-Vantaloom-Internal-Token` 标识调用者，传固定 `operation`、Connect `code` 和可选 `reason`。队列必须有界，发送有超时，记录因满载或发送失败丢弃的数量，在下一条成功上报时带上 `dropped`。Go SDK 提供自动流式上报与后台帮助方法，当前其他语言通过以上协议接入，任务管理器提供 Rust 接入示例。使用工作台的 `toast.error` 会自动纳入日志，前端其他明确捕获的错误可以通过 `ctx.emit("plugins/error", pluginId, error)` 上报。

使用 ureq 2 和 serde_json 的单进程 Rust 插件可以直接引入快照里的 `sdk/rust/diagnostics.rs`。启动时调用 `diagnostics::start(&env.kernel_url, &env.plugin_id, &env.internal_token)`，业务失败时调用 `diagnostics::report("domain.operation", "unavailable", "unknown")`。三项参数只传固定标识。该模块使用 32 条队列和 2 秒发送超时。官方插件目录结构可参照联网搜索。

错误日志只保存来源、版本、方法、时间、状态码、耗时、次数及固定原因。提交的备注不可包含正文、凭据、请求头、路径、会话标识或工具输出，内核不会把任意错误文本写入正式日志。每条最多 896 字节，每个插件最多 128 条，每账号最多 1024 条且单文件不超过 1 MiB。每台机器总计最多 8 MiB，新激活账号首次写入前预留 1 MiB，超限先淘汰最久未写的非活动账号错误日志。原子替换时另有至多 1 MiB 的临时副本。连续一分钟内的同类失败合并计数。开发日志仍供开发目录插件调试使用。

---

## 4. 必须复用的内核/系统能力（严禁重复造轮子）

任何插件凡涉及以下能力，**必须通过 `plugin.json` 的 `inject` / `optionalInject` 接线调用对应能力，严禁绕开自写**：

| 需求 | 必须接线的能力 | 正确做法 | 严禁的蠢错误 |
|---|---|---|---|
| **下载任何文件**（安装包、`.vtlx`、浏览器内核、模型/大文件） | `downloads.manager`（`builtin.downloads`） | 调用 `DownloadsService.StartDownload`（传 `ProxyId: "default"`、`ExpectedSha256`、`Origin`）+ `WatchDownloads` | 禁止用裸 `http.Client` / `curl` 直接下载文件（绕开下载管理、无断点续传、代理不到） |
| **发起外网 HTTP / Git 请求** | `network.proxy`（`builtin.network-proxy`） | Go 用 `sdk/go/outbound`：`&http.Client{Transport: outbound.Transport(outbound.Proxies(env), outbound.Default)}`，用户改了代理不用重建；报错用 `outbound.Reason(err)`，不带出地址里的密钥。其他语言调用 `NetworkProxyService.ResolveLocalProxyEndpoint(ProxyId: "default" 或用户指定 ID)`，直连时显式关掉宿主机的 `HTTP_PROXY`。`git` 子进程按 `outbound.ProxyURL` 的结果注入 `HTTP_PROXY`/`HTTPS_PROXY` | 禁止新建 `&http.Client{}` 直接访问外网或假设宿主机直连可用；禁止代理解析失败后静默切直连 |
| **读写敏感凭据 / API Key** | 内核 Vault（`/internal/kernel/vault/...`） | 明文 Key 只存 Vault，RPC 响应只返回 `hasKey` / 脱敏信息 | 禁止把 Key 写进 JSON 配置文件、日志或返回给前端 |
| **启动子进程**（Go 插件） | `sdk/go/proc` | 统一用 `sdk/go/proc` 启动（Windows 无黑框、统一进程树清理）。替用户或智能体启动的程序，环境从 `proc.UserEnviron()` 取，里面没有内核给插件的 `VTL_*` | 禁止直接 `exec.Command` 绕开 `proc`（`check-go-boundaries.mjs` 拦截） |
| **跨插件通信** | `plugin.json` 的 `inject` / `optionalInject` + `X-Vantaloom-Capability` | 经内核路由调用能力接口 | 禁止后端插件之间 Go `import`；禁止硬编码其他插件端口 |
| **长耗时安装/更新/下载类 RPC** | 内核/网关侧 `context.WithoutCancel` | 涉及下载或状态切换的变更 RPC 不能因前端切页/超时被取消；后台 goroutine 交接 `http.Client` 时不可提前 `defer client.CloseIdleConnections()` | 禁止把带短超时的请求 `ctx` 或提前关闭的连接池传给后台长任务 |
| **环境变量命名** | `VTL_*` 前缀 | v3 插件统一只读 `VTL_*`（如 `VTL_DATA_DIR`、`VTL_KERNEL_URL`、`VTL_INTERNAL_TOKEN`） | 禁止读取旧版 `VANTALOOM_*` 环境变量 |
| **错误处理** | 显式失败（Fail-Closed） | 参数/配置缺失返回 `FailedPrecondition`（HTTP 412），上游失败返回 `Unavailable`（HTTP 503） | 禁止静默吞错、写假成功、或失败时偷偷切换渠道/代理 |

---

## 5. 发布

所有官方插件仓共用一个发布工作流，仓里只放 `.github/workflows/release.yml`：

```yaml
name: Release

on:
  push:
    tags: ["v*.*.*"]

permissions:
  contents: write
  id-token: write   # 发 npm 用，仓库不存 npm 令牌

jobs:
  release:
    uses: Vantaloom/Vantaloom-plugins/.github/workflows/release-plugin.yml@plugin-sdk
    secrets:
      VTLX_SIGNING_PRIVATE_KEY: ${{ secrets.VTLX_SIGNING_PRIVATE_KEY }}
```

### 5.1 流程

在插件仓目录运行 `python ../../Vantaloom-ui/scripts/plugin-release.py tag --apply`，它核对清单、版本和提交，同步 SDK 快照，推送标签。其余由 CI 完成：

1. **编译**。有 `go.mod` 的用一台机器交叉编译六个平台，有 `Cargo.toml` 的按平台分机器。先跑测试。**Rust 插件禁止在本机编译**，仓里提交 `Cargo.lock`。
2. **构建界面**。根目录有 `package-lock.json` 就先按它装依赖，有 `ui/**/*.test.ts` 就先跑，每个 `ui/` 目录再过 `tsc` 和构建。`web/` 是产物，不提交。没有 `ui/` 的仓原样使用提交进去的 `web/`。
3. **打包签名**。每个平台一个 `<仓库名>-v<版本>-<平台>.vtlx`，加一份 `plugin.json`。平台是 `windows`、`linux`、`darwin` 各 `amd64` 与 `arm64`。
4. **发布**。同一批包发到 GitHub Release 和 npm（`@vantaloom/<仓库名>`，每个平台一个版本，如 `1.2.3-win32-x64`）。npm 没成功时只重跑 `npm` 任务。

程序的来源：单个插件编译仓库根目录，领域包的几个插件写了不同的 `program` 时，各自放在 `cmd/<程序名>`。`companions` 里的程序按 `source` 编译，和插件的程序放在一起。需要平台原生依赖的插件（如桌面壳）在自己的工作流里编译，上传成 `programs-<平台>` 附件，再以 `prebuilt: true` 调用共用流程。

### 5.2 清单

官方插件必须有 `id`、`name`、`version`、`api`、`publisher`（`Vantaloom`）、`official`（`true`）、`category`、`summary`、`description`、`permissions`，仓里要有 `LICENSE`，缺一项 `tag` 就停下。`category` 决定在市场里归哪一类：

| 值 | 市场里的名字 |
| --- | --- |
| `chat` | 对话 |
| `expert` | 智能体 |
| `channel` | 模型渠道 |
| `tool` | 工具 |
| `workspace` | 文件与终端 |
| `network` | 多机互联 |
| `panel` | 视图与面板 |
| `bot` | 机器人 |

名字和说明的英文写在 `translations`，市场和已安装页按界面语言显示，没写的用原文。官方插件必须写全，领域包里的每个插件也要写。界面里的其他文字仍放各自的 `i18n.ts`。

```json
"name": "终端",
"summary": "在左栏和右侧标签页里开终端",
"translations": { "en": { "name": "Terminals", "summary": "Open terminals in the left rail and in tabs on the right", "description": "…" } }
```

### 5.3 签名

`official.`、`builtin.`、`core.`、`system.` 开头的 ID 只给 Vantaloom 官方插件用，没有可信签名的包一律拒收。底座认哪些公钥写在 `sdk/go/pluginapi/official_keys.json`，打标签和打包时都按它核对。底座只认根公钥，每个仓用自己的密钥，由根密钥发一份只对该包有效的证书，所以新增插件不用更新底座。

新仓运行一次 `python ../../Vantaloom-ui/scripts/plugin-release.py key --apply`：私钥直接写进该仓的 Actions Secrets，不落盘也不显示。公钥和证书写进 `signing.json`，提交进仓库。根密钥只在维护者手里，默认位置是 `~/.vantaloom-signing/root.key`。

某个仓的密钥泄露时，把它的公钥加进 `official_keys.json` 的 `revoked`，发一版 Vantaloom，再给该仓换密钥并发新版本。根密钥泄露同样处理，另外换上新的根公钥，给每个仓重新签发证书。用户更新 Vantaloom 后，旧密钥签的包就装不上了。已经装好的不受影响。

### 5.4 特殊权限

插件的方法默认谁都能调用：工作台页面、本机别的插件、连着的别的机器。要收紧的写进 `plugin.json` 的 `access`，底座按它拦，不认识任何插件的方法名：

```json
"access": {
  "/vantaloom.plugins.demo.v1.DemoService/Pair": ["pages", "plugins"],
  "/vantaloom.plugins.demo.v1.DemoInternalService/": ["plugins"]
}
```

键是完整路径，以 `/` 结尾的管住下面全部方法，最长的说了算。值可以写 `pages`、`plugins`、`peers`（别的机器），或下面 `grants` 里的一种授权。会改本机配置、配对或授权的方法都不要留给 `peers`。规则见 `sdk/go/pluginapi/access.go`。

少数插件要做别的插件不能做的事，在 `plugin.json` 的 `grants` 里声明，可用的值见 `sdk/go/pluginapi/grants.go`。只对官方插件生效，别人写了没有用。底座不按插件名放行。要用 Hub 的新接口写 `"hub:/api/…"`，经账号以当前用户的身份访问，不用更新底座。登录、密码、兑换和管理接口不开放。

社区插件的上架要求见 [`Vantaloom-plugins` 的 CONTRIBUTING.md](https://github.com/Vantaloom/Vantaloom-plugins/blob/main/CONTRIBUTING.md)。

---

## 6. 发布前自检清单（门禁）

- [ ] `plugin.json` 中 `command` 为数组，`routes` / `provides` / `inject` / `optionalInject` 准确完整
- [ ] 所有文件下载走 `downloads.manager`，所有外网请求走 `network.proxy`，所有密钥走 Vault
- [ ] `plugin.json` 写了 `api`，值不高于目标用户的 Vantaloom 版本
- [ ] 有界面的插件通过 `tsc`、`check.mjs` 和 `build.mjs`，停用后界面完全复原
- [ ] 原样拉起真内核测试通过（握手、Token 鉴权、JSON + Proto 双编码、错误码、stdin EOF 干净退出）
- [ ] Go 插件通过 `node scripts/check-go-boundaries.mjs` 与各自模块 `go test ./...`
- [ ] 改动涉及 SDK 或协议时，`python scripts/plugin_sdk.py verify` 确认全部独立插件仍能编译、合规范
- [ ] 独立仓 6 平台 GitHub Actions Release 全绿且 `node scripts/external-plugins.mjs prefetch` 校验通过

## 界面状态保存

用户选定的页面、面板、标签顺序与焦点、树展开、阅读位置、排序和视图偏好都通过 `ctx.uiState.use` 或 `useUiState` 保存到后端。按账号及相应机器、工作区或会话隔离。浏览器存储只做首屏缓存，资源引用使用 `backendOnly`。组件内存只用于临时交互和测量缓存。

标签在 `registerKind` 中声明 `persistParams`，只列恢复所需的定位字段。自行补开的终端或网页还要提供 `resourceIds`。不要存凭据、命令输出、文件或差异正文。恢复和远端同步不触发关闭资源的回调。验证刷新、主动关闭、异步注册和切换账号。
