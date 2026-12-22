# 贡献 Vantaloom 插件

首次上架只向 [sources.json](sources.json) 的数组追加一条公开 GitHub 仓库地址，例如 `https://github.com/yourname/plugin-example`，运行 `node scripts/validate-registry.mjs` 后提交 PR。每个仓库对应一个插件。版本、简介、文件地址和摘要均由 Hub 从正式 Release 获取。以后只在插件仓发版。撤下插件可从地址簿删除仓库。

每个仓库对应一个包，包里可以只有一个插件，也可以是同一领域的几个插件（领域包），一起更新，用户可以逐个停用。

## 1. 开发

完整规范见 [插件开发规范](https://github.com/Vantaloom/Vantaloom-plugins/blob/plugin-sdk/sdk/SKILL.md)，能用的模块、扩展点、服务和事件列在[公开接口清单](https://github.com/Vantaloom/Vantaloom-plugins/blob/plugin-sdk/sdk/web/SURFACE.md)。官方插件和社区插件用的是同一份接口，工作台自己的界面也是这样做的。

`.vtlx` 是一个 ZIP 包：

```text
plugin.json                      清单
SIGNATURE.json                   签名，由 vtlx-pack 写入
web/index.mjs、web/style.css     界面（可选）
bin/<系统>-<架构>/plugin(.exe)     后端程序（可选，语言不限）
```

界面源码放在 `ui/`，`tsconfig.json` 继承 SDK 里的 `sdk/web/tsconfig.json`。检查和构建用 SDK 自带的工具，不用自己配置打包：

```bash
git clone --branch plugin-sdk --depth 1 https://github.com/Vantaloom/Vantaloom-plugins sdk-snapshot
npm install --prefix sdk-snapshot/sdk/web
node sdk-snapshot/sdk/web/node_modules/typescript/bin/tsc -p .   # 类型
node sdk-snapshot/sdk/web/check.mjs                              # 界面规范
node sdk-snapshot/sdk/web/build.mjs                              # 产出 web/
```

开发时在「已安装插件」里挂载开发目录，改完重新构建再点重载。

---

## 2. 发布规范

- 在插件仓根目录提供开源许可证、构建说明和 plugin.json。清单必须包含 id、name、publisher、version、api、summary、description、category 和 permissions（字符串数组，没有就写 `[]`）。有界面的写 `"frontend": { "entry": "web/index.mjs", "css": "web/style.css" }`。api 是用到的接口版本，工作台版本不够时会提示先更新 Vantaloom。
- 社区插件 ID 使用 `community.<GitHub 用户名小写>.<插件名>`，例如 `community.yourname.example`，提供 license 字段，official 设为 false。官方身份由 Hub 根据仓库归属和 ID 核验。
- 标签使用 `vX.Y.Z`，与 plugin.json 的 version 一致。发布正式 Release，上传原始 plugin.json 和按平台分别签名的 .vtlx。每个文件名使用 `<仓库名>-vX.Y.Z-<平台>.vtlx`，平台为 windows-amd64、windows-arm64、darwin-amd64、darwin-arm64、linux-amd64、linux-arm64。社区插件可只提供支持的平台。包内清单应与 Release 清单一致。
- [公开 SDK 与发版工具](https://github.com/Vantaloom/Vantaloom-plugins/tree/plugin-sdk) 包含 Go 接口、生成协议、Windows 资源、vtlx-pack 和官方仓的升版脚本。可参考[官方托盘插件](https://github.com/Vantaloom/plugin-system-tray)。使用 CI 密钥 VTLX_SIGNING_PRIVATE_KEY 签名，逐包验签。修复已发布内容时递增版本。
- Hub 只采集最新正式版，按附件的 GitHub SHA-256 摘要生成目录。工作台从 Hub 获取目录，按本机系统和架构选择一个包，从作者的 Release 或 Hub 的副本下载，校验摘要和签名后安装。
