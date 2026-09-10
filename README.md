# Vantaloom Plugins

Vantaloom 的**第一方可选插件**与**示例插件**。两类都**不随本体分发**。

## 目录

| 目录 | 是什么 |
|---|---|
| `first-party/` | 官方开发、但不内置的插件包。要用得手动安装 |
| `examples/` | 示例插件——写给插件开发者看的参考实现，不是给终端用户装的 |

## 安装

在「设置 → 插件 → 安装」里填插件目录的绝对路径（或打包后的 `.vtlx`），
按提示逐项授权并启用。

```
D:\path\to\Vantaloom-plugins\first-party\external-channel
```

## 为什么不在主仓

0.15.29 起官方可选目录（catalog）从本体移除：非系统插件一律等插件市场上线后
分发。而**示例插件必须独立于本体**是 0.16.4 的明确裁定——示例的作用是「以写插件
来打磨插件系统」，如果它能靠主仓里的私有接口跑起来，那它就证明不了插件系统本身
够用。放进独立仓之后，示例只能用公开的插件能力面，缺什么一眼就看得出来。

同一条裁定还要求：**为插件加的宿主能力必须是通用的**（任何插件申请到 scope 都能
用），且**必须写进对外插件文档**——不写就退化成「为某一个插件开的私有接口」。

## 真正内置的插件不在这里

用户明确要内置的插件住在主仓 `apps/api/internal/plugins/builtin/`，编译进后端
二进制。今天只有 office-suite 一个。

## 文档

插件系统的对外开发文档由 Hub 提供：<https://vanta.timefiles.online/docs>
（源码在 Vantaloom-hub 仓的 `server/internal/api/extdocs/`，内嵌进 hub 二进制）。

设计文档在主仓 `docs/plugin-system-design.md`（v1 现状）与
`docs/plugin-system-v2-roadmap.md`（要走到哪里）。

## 历史

2026-09-11 从主仓 `plugins/` 与 `examples/plugins/` 用 `git subtree split` 迁出，
提交历史完整保留。
