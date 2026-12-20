// Package filehistory 是文件改动历史的核心库：哪些文件进快照、怎么算 diff、内容存哪、
// 改动怎么记账、历史版本怎么读。纯 Go、无 HTTP、无全局状态，移植自旧版 0.23.31
// （apps/api/internal/agenttools 与 server/agent_file_history.go），阈值与规则语义保持一致。
//
// 组成：
//
//   - 规则（rules.go、default_rules.json）：「哪些文件可以进快照 / diff」是一份数据文件，
//     不是代码里的表。LoadRules 读（不存在时用内置默认播种），SaveRules 校验后原子写，
//     DefaultRules 返回内置默认；NewFilter 把规则编译成 Filter。
//   - 过滤（filter.go、ignore_rules.go）：gitignore 语法引擎。判定顺序：版本库内部目录永远
//     跳过 → 用户保留规则 → 实时 .gitignore 的反选 → 内置排除 → 追加排除 → .gitignore 排除。
//     被排除的目录整棵剪掉，例外是嵌套仓库与保留规则指向的子路径。读过的 .gitignore 按
//     Filter 实例冻结，一轮起止两次扫描判定一致。
//   - 文本判定（text_detect.go）：IsBinary（抽样启发式）、IsText（整份严格）。
//   - diff（linediff.go、unified_diff.go）：行级 diff（首尾剥离 → 精确 LCS → patience 锚点），
//     UnifiedDiff 出界面用的完整上下文 diff，CondenseDiffForModel 压成给模型的窄 hunk。
//   - 对象仓（object_store.go、object_codec.go、object_gc.go）：sha256 内容寻址，
//     `<root>/sha256/<2>/<64>`，原子写、复用时刷新 mtime、能压就 zstd 压（名字仍是原始
//     内容的 sha256）。GC 只在引用集合完整构建出来时才删东西。
//   - 工作区扫描（workspace_scan.go）：每轮起止增量扫描一个根目录（持久索引 + jj 式 mtime
//     信任规则），DiffTrees 出改动，FilterRunDiffChanges / BuildRunDiffRecord 组装 run-diff 记录。
//   - 命令快照（command_snapshot.go）：CommandIsEditClass 判断一条 shell 命令是否「明确在改
//     某个文件」，SnapshotRoot / DiffSnapshots 对这类命令做前后快照与 diff。
//   - 账本（ledger.go、file_versions.go）：只追加的 mutations.jsonl（MutationRecord 的 JSON
//     形状与旧版一致），按文件列历史版本、读某一版内容。
//
// 出错一律返回错误，不做静默回退。刻意的容忍只有这几处：仓库里 .gitignore 的坏行按 git
// 的做法忽略；扫描途中消失的文件跳过；读不了内容的文件记成只有大小与时间的条目，读不了的
// 条目让结果标 Capped（不完整）；mutations.jsonl 末尾没写完的半条记录（进程死在追加中途）
// 当作不存在，下一次追加时截掉。
package filehistory
