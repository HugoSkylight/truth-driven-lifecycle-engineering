# Claim

## Preflight

1. 读取当前 GitLab identity、消费仓默认分支、开放 Issue、目标 Issue 的 assignee、labels、
   checklist、Milestone 和关联 MR。
2. 发现已有 assignee 时不得抢占。当前用户已被指派时可以继续，但仍要读取最新状态。
3. 运行时按消费仓约定发现 ready/doing/review/blocked/done 的实际 label 名称，不假设 scoped label
   一定存在。缺失时使用 assignee 和标准评论表达状态，不自行创建 label。名称语义与写入命令
   见 [GitLab label 与远端写入](labels.md)。
4. Parent Plan 的 `Delivery DAG` 表是单一事实源（最后一列 `Track (!MR or #Child)`）：默认直接用父票单表 + `!MR` 追踪状态，不强制为每个 Unit 建冗余抄写子票；仅当跨人异步派单确需 `#Child` 时才认领子票。

## Choose Topology

按 [分支拓扑与 MR 树集成](milestone-integration.md) 判定交付路径：

已接受且在途的 Plan 未声明 `Delivery carrier` 时，按原有 target 和门禁继续，不从 Unit 数量推断树，也不自动改写 Plan。迁移须由 Plan owner 按授权更新声明。

1. 同一 US 或功能需要多个 Unit：必须在 Parent Plan 声明 `Delivery carrier` 与 `Design baseline` 的 `- Target: <branch>@<sha>`，使用 `Autopilot-stack` 根 MR 树（`tree`）。Unit MR 的 target 是解析后的 target：本行 `Target` 非空取其父 Unit 分支，留空取集成分支。只有根 MR 指向消费仓默认分支。
2. 单个完整 Unit、L1-L4 设计变更，或彼此独立、各自完整的交付：使用 `Autopilot-full`（`direct`，target 为消费仓默认分支）。

把判定结果写入工作记录，不写进 SSOT：

```text
delivery mode: direct (Autopilot-full) | tree (Autopilot-stack)
mr role: direct | unit U-XX | root
issue: #<iid>
milestone: none | %<iid>
source branch: <branch>
target branch: <resolved target branch>@<sha read at branch creation>
```

解析后的 target 在远端不存在时不开工该 Unit：集成分支缺失报告拓扑写者创建，父 Unit 分支缺失等父 Unit owner 推送；Unit owner 不自建集成分支，也不代推他人分支。根 MR 的 source 就是集成分支，不另切工作分支。

## Claim And Branch

认领时尽量在一次更新中完成 assignee、ready -> doing 和消费仓已有的 AI 参与标签，然后立即
read-back。发现竞争或状态漂移时停止并重新读取，不覆盖他人状态。字段发现、候选询问与挂载
要求见 [submit](submit.md) 的「Issue 与 MR 的挂载字段」。

成功后评论：

```markdown
> *认领: 开始处理 <范围>，交付模式为 <direct|tree>，MR 角色为 <direct|unit U-XX|root>，target 为 `<resolved target>`。*
```

工作分支从其 MR target 的最新 commit 创建，命名遵循消费仓分支约定；消费仓未约定时使用
`<issue-iid>-<short-kebab-slug>`。

不得从陈旧本地分支或另一个 Issue 分支派生。分支已存在、被其他 worktree 占用或远端 head
与预期不一致时，先检查任务归属、dirty state 和差异。同一任务且干净、无并行执行冲突的
worktree 可复用，也可从正确目标安全创建隔离分支；归属不清、存在冲突或需要覆盖时再请求
选择。不得覆盖他人工作。
