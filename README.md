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

浏览器插件（`@vantaloom/browser-plugin-*`）由 `scripts/build-browser-plugin.ps1`
构建，产物为按平台的 npm 包 / tgz，同样走手动安装。
