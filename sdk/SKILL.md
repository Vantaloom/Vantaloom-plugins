---
name: vantaloom-plugin-development
description: Authoritative engineering specification for building, wiring, testing, and releasing Vantaloom v3 backend plugins in any language (Rust, Go, TypeScript/Bun/Node, Python). Use whenever creating a new plugin, migrating a builtin to a standalone repo, or rewriting a plugin in Rust.
---

# Vantaloom 插件开发规范（持续维护）

> 本文件位于 `sdk/SKILL.md`，随协议、SDK 与发版流水线演进持续更新。所有内置插件（`builtin.*`）与独立公开仓插件（`Vantaloom/plugin-*`）均必须遵守以下硬性规则。

---

## 1. 仓库边界与独立发版原则

1. **一插件一独立仓**：独立拆出的插件放在各自仓库（如 `Vantaloom/plugin-web-search`、`Vantaloom/plugin-acp-*`、`Vantaloom/plugin-vmh`），**严禁把插件源码或构建工作流放进 `Vantaloom/Vantaloom-plugins`**（该仓只做纯注册/清单索引）。
2. **目录与插件 ID 不带语言后缀**：实现语言（Rust / Go / TS / Python）是内部细节，仓库名与 `plugin.json` 的 `id` 均不加 `-rs` / `-go` 等后缀。
3. **跨仓声明式组装**：独立仓通过自身 GitHub Actions 编译 6 平台内容寻址二进制并发布 Release + `<name>-release-manifest.json`；主仓只需在 `release/external-plugins.json` 登记 `artifactRepo` + `artifactReleaseTag` + `manifestAsset`，打包时零本地交叉编译、零重复上传到 `Vantaloom-releases`。
   **源码只有一份**：登记过的插件不许在主仓 `plugins/` 再放副本，边界检查和打包都会报错。源码运行的内核按同一份清单编译旁边检出的 Go 独立仓，Rust 插件使用清单固定标签的云端产物。
4. **独立语义化版本**：插件版本号由 `plugin.json` 独立维护，不随主产品 `VERSION` 变动；未变更组件靠 SHA256 在客户端与 Release 间原地复用。

---

## 2. 传输协议与语言/SDK 选择

### 2.1 轻量多语言协议（`loopback-http`，新插件与 Rust 重写首选）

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

### 2.2 官方 SDK 与语言选型指南

| 场景 | 推荐语言与 SDK | 实测体积 / 空转 RSS | 说明 |
|---|---|---|---|
| **长期稳定、低耦合常驻插件** | **Rust**（`sdk/rust` 或零/轻依赖 crate） | ~0.3–2.6 MiB / 2–4.4 MiB | 公开仓免费 6 平台 Actions CI 编译，体积与内存最优 |
| **需要复用 Go 核心库或高频迭代** | **Go `sdk/go/pluginlite`**（仅需 `loopback-http`）或 `sdk/go/plugin`（需 Yamux/RawStream） | ~8–15 MiB / 8–16 MiB | 避免无必要引入 `wazero`、重型 CGO 或大依赖 |
| **轻量脚本/快速迭代工具** | **TS/JS（共享 Bun 运行时 + `sdk/ts/vantaloom-plugin.mjs`）** 或 **Python（`sdk/python/vantaloom_plugin.py`）** | 脚本 <5 KiB | **禁止**为每个插件做 `bun build --compile`（单文件 ~155 MiB） |

---

## 3. 必须复用的内核/系统能力（严禁重复造轮子）

任何插件凡涉及以下能力，**必须通过 `plugin.json` 的 `inject` / `optionalInject` 接线调用对应能力，严禁绕开自写**：

| 需求 | 必须接线的能力 | 正确做法 | 严禁的蠢错误 |
|---|---|---|---|
| **下载任何文件**（安装包、`.vtlx`、浏览器内核、模型/大文件） | `downloads.manager`（`builtin.downloads`） | 调用 `DownloadsService.StartDownload`（传 `ProxyId: "default"`、`ExpectedSha256`、`Origin`）+ `WatchDownloads` | 禁止用裸 `http.Client` / `curl` 直接下载文件（绕开下载管理、无断点续传、代理不到） |
| **发起外网 HTTP / Git 请求** | `network.proxy`（`builtin.network-proxy`） | 调用 `NetworkProxyService.ResolveLocalProxyEndpoint(ProxyId: "default" 或用户指定 ID)`；直连时显式设 `Transport.Proxy = nil` 防宿主机 `HTTP_PROXY` 串入；`git` 子进程按解析结果注入 `HTTP_PROXY`/`HTTPS_PROXY` | 禁止新建 `&http.Client{}` 直接访问外网或假设宿主机直连可用；禁止代理解析失败后静默切直连 |
| **读写敏感凭据 / API Key** | 内核 Vault（`/internal/kernel/vault/...`） | 明文 Key 只存 Vault，RPC 响应只返回 `hasKey` / 脱敏信息 | 禁止把 Key 写进 JSON 配置文件、日志或返回给前端 |
| **启动子进程**（Go 插件） | `sdk/go/proc` | 统一用 `sdk/go/proc` 启动（Windows 无黑框、统一进程树清理） | 禁止直接 `exec.Command` 绕开 `proc`（`check-go-boundaries.mjs` 拦截） |
| **跨插件通信** | `plugin.json` 的 `inject` / `optionalInject` + `X-Vantaloom-Capability` | 经内核路由调用能力接口 | 禁止后端插件之间 Go `import`；禁止硬编码其他插件端口 |
| **长耗时安装/更新/下载类 RPC** | 内核/网关侧 `context.WithoutCancel` | 涉及下载或状态切换的变更 RPC 不能因前端切页/超时被取消；后台 goroutine 交接 `http.Client` 时不可提前 `defer client.CloseIdleConnections()` | 禁止把带短超时的请求 `ctx` 或提前关闭的连接池传给后台长任务 |
| **环境变量命名** | `VTL_*` 前缀 | v3 插件统一只读 `VTL_*`（如 `VTL_DATA_DIR`、`VTL_KERNEL_URL`、`VTL_INTERNAL_TOKEN`） | 禁止读取旧版 `VANTALOOM_*` 环境变量 |
| **错误处理** | 显式失败（Fail-Closed） | 参数/配置缺失返回 `FailedPrecondition`（HTTP 412），上游失败返回 `Unavailable`（HTTP 503） | 禁止静默吞错、写假成功、或失败时偷偷切换渠道/代理 |

---

## 4. 独立插件仓 6 平台 Release 规范

每个独立插件仓（`Vantaloom/plugin-<name>`）需包含 `.github/workflows/release.yml`：
1. **触发**：push tag `v*` 与 `workflow_dispatch`。
2. **6 个平台**：
   - 覆盖 `linux`、`darwin`、`windows` 各 `amd64` 与 `arm64`。
   - 纯 Go 插件用一台 `ubuntu-latest` 以 `CGO_ENABLED=0` 交叉编译全部六个平台，不开六台机器。
   - Rust 与带原生依赖的插件按平台选机器：`ubuntu-22.04`、`ubuntu-24.04-arm`、`macos-latest`（两个架构共用）、`windows-latest`、`windows-11-arm`。
   - **Rust 插件只在 GitHub Actions 编译和测试，禁止在本机运行 cargo**。本机用 `node scripts/external-plugins.mjs setup` 下载产物。Rust 仓提交 `Cargo.lock`，固定每次 CI 的依赖版本。
3. **资产命名（内容寻址）**：`<platform>-vantaloom-<safe-id>-<version>-<sha12><ext>`。
4. **Release 清单产物**：`<dirName>-release-manifest.json` + `SHA256SUMS.txt`，包含：
   - `pluginId`、`dirName`、`version`、`artifactRepo`、`artifactReleaseTag`、`pluginJson`、`targets[<platform>] = { name, assetName, sha256, sizeBytes }`。
5. **SDK 来源**：Go 插件的 `go.mod` 用 `replace` 指向 `../../Vantaloom-ui`。工作流把 `Vantaloom/Vantaloom-plugins` 的 `plugin-sdk` 分支检出到该位置，写 `ref: plugin-sdk`，不固定提交。该分支由主仓 `scripts/plugin_sdk.py` 导出，桌面发版和插件打标签时自动同步，禁止手改。
6. **发布**：在插件仓目录运行 `python ../../Vantaloom-ui/scripts/plugin-release.py tag --apply`，它核对版本、同步 SDK 快照、推送标签，其余由 CI 完成。
7. **接入主仓**：在主仓 `release/external-plugins.json` 添加一条声明即可被 `scripts/release.py ship` 自动拉取并写入客户端 `bootstrap-manifest.json`。

---

## 5. 发布前自检清单（门禁）

- [ ] `plugin.json` 中 `command` 为数组，`routes` / `provides` / `inject` / `optionalInject` 准确完整
- [ ] 所有文件下载走 `downloads.manager`，所有外网请求走 `network.proxy`，所有密钥走 Vault
- [ ] 原样拉起真内核测试通过（握手、Token 鉴权、JSON + Proto 双编码、错误码、stdin EOF 干净退出）
- [ ] Go 插件通过 `node scripts/check-go-boundaries.mjs` 与各自模块 `go test ./...`
- [ ] 改动涉及 SDK 或协议时，`python scripts/plugin_sdk.py verify` 确认全部独立 Go 插件仍能编译
- [ ] 独立仓 6 平台 GitHub Actions Release 全绿且 `node scripts/external-plugins.mjs prefetch` 校验通过
