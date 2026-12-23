# Vantaloom 插件 SDK

此分支是 Vantaloom 主仓自动导出的快照，包含独立插件使用的 Go 接口、生成的协议代码、多语言轻量 SDK、开发规范、vtlx-pack 和单插件发布脚本。内容只由主仓的 `scripts/plugin_sdk.py` 写入，请勿直接修改。

## 目录层级

需要 Go 1.26 和 Python 3.12 以上。把本分支检出到 `Vantaloom-ui`，独立插件分别检出到平级目录下的 `plugin-*`，例如 `Vantaloom-plugin-repos/plugin-web-search`。插件的 `go.mod` 通过 `../../Vantaloom-ui` 定位 SDK。父目录可以改名，相对层级要保持。

插件仓的 CI 用 `ref: plugin-sdk` 取本分支的最新内容，不固定提交。某次构建用到的提交可在该次 CI 的检出日志里查到。

## 维护者：同步快照

在主仓根目录运行。桌面发版（`release.py publish/ship --apply`）和 Go 插件打标签（`plugin-release.py tag --apply`）会自动执行同步，平时不需要手动推送。

```bash
python scripts/plugin_sdk.py check         # 快照是否与主仓当前提交一致，各插件工作流是否都取本分支
python scripts/plugin_sdk.py verify        # 用当前提交的快照逐个检查独立插件的 Go 代码和界面，可在后面写插件名只查几个
python scripts/plugin_sdk.py sync          # 预览变化的文件
python scripts/plugin_sdk.py sync --push   # 获授权后推送到公开仓
```

快照会公开。`sdk/` 与 `proto/` 不得放入私有业务代码、凭据或生产数据。测试文件不导出。

## 发布一个插件

在插件仓根目录运行。首次发布使用清单里的初始版本，后续按需递增 patch、minor 或 major。

```bash
python ../../Vantaloom-ui/scripts/plugin-release.py bump patch
git diff -- plugin.json
```

把清单和功能变更一起提交，合入并推送 main。预检后确认输出的仓库、版本和提交，再推送标签。

```bash
python ../../Vantaloom-ui/scripts/plugin-release.py tag
python ../../Vantaloom-ui/scripts/plugin-release.py tag --apply
```

`Vantaloom-ui` 是本快照而非主仓时，同一个脚本位于 `../../Vantaloom-ui/release.py`，且不会同步快照。

CI 用本分支的 `.github/workflows/release-plugin.yml` 编译、签名并发布，各仓的 `release.yml` 只负责调用它。写法、清单要求和签名密钥见 [`sdk/SKILL.md`](sdk/SKILL.md) 第 5 节。

本地可以走一遍除发布以外的步骤，工作目录要是新的：

```bash
python ../../Vantaloom-ui/release.py build v1.0.0 ../../preview   # Rust 插件只在 CI 编译
npm install --prefix ../../Vantaloom-ui/sdk/web && python ../../Vantaloom-ui/release.py web v1.0.0 ../../preview   # 有 ui/ 时
VTLX_SIGNING_PRIVATE_KEY=<测试密钥> python ../../Vantaloom-ui/release.py pack v1.0.0 ../../preview
```

标签推送后若构建失败，在同一提交上修复环境并重跑 CI。需要改代码时递增版本再发。
