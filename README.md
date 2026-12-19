# Vantaloom 插件 SDK

此快照包含独立插件使用的 Go 接口、生成的协议代码、vtlx-pack 和单插件发布脚本。需要 Go 1.26 和 Python 3.10 以上。把本仓检出到 Vantaloom-ui，插件检出到同级目录 vantaloom-official-plugins 下，与插件 go.mod 的相对路径一致。

在单个插件根目录执行以下命令。首次发布使用清单里的初始版本，后续再按需递增 patch、minor 或 major。

```bash
python ../../Vantaloom-ui/release.py bump patch
git diff -- plugin.json
```

把清单和功能变更一起提交，合入 main。同步本地 main 后预检，确认输出的仓库、版本和提交，再推送一个标签。

```bash
python ../../Vantaloom-ui/release.py tag
python ../../Vantaloom-ui/release.py tag --apply
```

插件仓在 Actions Secrets 配置 VTLX_SIGNING_PRIVATE_KEY（Base64 编码的 Ed25519 私钥）。CI 在独立步骤里测试、编译、签名并逐包验签。每个正式 Release 提供六个架构各自的 .vtlx 和一份 plugin.json。清单中的名称、简介、详细描述和权限供索引读取，标签必须和清单版本一致。

本地预演使用新的工作目录，例如先执行 `python ../../Vantaloom-ui/release.py build v1.0.0 ../preview`，再在签名环境执行 `python ../../Vantaloom-ui/release.py pack v1.0.0 ../preview`。标签推送后若构建失败，在同一提交上修复环境并重跑 CI。若需要改代码，递增版本再发。
