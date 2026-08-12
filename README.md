# 第一方可选插件（不随本体安装）

这里存放官方开发、但**不随 Vantaloom 本体分发**的插件包源码。0.15.29 起官方
可选目录（catalog）从本体移除：非系统插件一律等插件市场上线后分发，在那之前
通过「设置 → 插件 → 安装」手动安装。

## 手动安装

在插件设置页的安装入口填入插件目录的绝对路径（或打包后的 `.vtlx`）：

```
D:\Projects\Vantaloom-ui\plugins\external-channel
```

安装后按提示逐项授权并启用。

## 清单

| 插件 | 说明 |
|---|---|
| `external-channel` | 外部信道：外部智能体经 `POST /v1/plugin-serve/external-channel/send` 与 `/wait` 远程联络你。 |
| `expert-backend` | 后端工程师专家智能体预设：API 契约、数据一致性、可观测性等决策规则人格。 |
| `expert-designer` | 设计师专家智能体预设：设计工作流人格 + `/design` 全局命令（注入设计模式组合技）。 |
| `expert-frontend` | 前端工程师专家智能体预设：设计系统、组件架构、可访问性、性能预算 + `/ui` `/perf` 命令。 |
| `expert-mc-ops` | Minecraft 服务器运维专家智能体预设。 |
| `expert-mc-plugin` | Minecraft 插件开发专家智能体预设。 |
| `expert-refactor` | 重构专家智能体预设：分层、去重、命名与小步安全重构决策规则。 |
| `expert-tutor` | 讲解导师专家智能体预设：循序渐进的教学与答疑人格。 |

`expert-*` 七个专家智能体 0.15.29 起从内置系统插件移出（不再随本体分发），
安装后各自注册一个专家智能体预设（部分附带斜杠命令），按需装用。

浏览器插件（`@vantaloom/browser-plugin-*`）由 `scripts/build-browser-plugin.ps1`
构建，产物为按平台的 npm 包 / tgz，同样走手动安装。
