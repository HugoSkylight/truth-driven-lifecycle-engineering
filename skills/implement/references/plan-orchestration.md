# 多 Unit Plan 编排与根 MR 收口

仅在执行包含多个 Unit、前置底座 `U-00` 或声明 `Delivery carrier` 的 Parent Plan / MR 树时读取本文件；单 Unit 免 Plan 直认领任务无需加载。

## 1. Plan Guided Entry（`plan=<parent-iid>`）

支持 `plan=<parent-iid> unit=<child-iid>` 直进单 Unit，或仅给 `plan=<parent-iid>` 进入 guided 模式：

- **只读探索**：先读 Parent、Children、blocking links、related MR、Contract/FT 指针、写面与 live frontier，不写代码、不建分支或 MR，也不替代 `to-plan`/`to-contract` 裁决设计。
- **指针型 Goal**：只在会话内列出 Plan/Unit/Contract 路径、FT ID、frontier 命令、写面、验证入口、授权动作与停止条件，不复制 AC/Contract/Plan 正文，不建仓内过程文件；执行前重读 live facts。
- **只问执行决策**：并发度、独立 Unit 推进策略、共享写面处理、环境受限项处置、merge 目标与授权及 review 方式。发现 Contract/L3/DAG 歧义时停止受影响范围并回对应 owner。

## 2. Frontier 派发、并行隔离与 `session_skip_set`

- 从原生 Issue/PR/MR 与 `git merge-base --is-ancestor` 实时核对 `RUNNABLE` frontier（若消费仓自有 `make plan-check` 可同步运行）：依赖 MR 必须对应目标 Task、已合入声明 target 且祖先可达（关 Issue、错 target MR 或“done”文字均不解锁依赖）。
- 依赖满足且写面与认领账本项互不重叠的 Unit 使用独立 worktree 并行；执行者间只传 context pointers（Contract 路径、Issue/iid、commit、`E2E/FT/PBT` ID）以及该 Unit 写面命中的仓库 lint/代码质量规则与数值阈值摘要（附配置路径指针与验证命令，无则显式标明）。
- 每轮派发前从 `RUNNABLE` 扣除已有活跃代理/占用工作树的 Unit 与 `session_skip_set`，得 `effective_runnable`。`session_skip_set` 仅存当前会话（记录 Unit ID、人工介入原因、owner 与恢复条件），绝不视为 `done` 或解锁后继。
- Unit 级人工等待按 `ship-workflow` 写入阻塞评论或切换消费仓 `gitlab_issue_status_labels` 绑定为 `blocked` 的既有 label（不新造 label）。`effective_runnable` 为空且存在未恢复 skip Unit 时停止整个 Plan Goal 交还 Human；恢复后重读 live frontier。
- 环境受限检查记 `NOT_RUN`（owner、原因、真实执行计划），不计入 Unit 完成或根 MR 收口，Plan Closeout 时仍须实跑。

## 3. 根 MR 收口（声明 `Delivery carrier` 的 MR 树）

全部 Unit `done` 且 `CARRIER` 为 `runnable` 时准备根 MR（已存在则更新，不再新开）。集成、取证、评审及返修各自须在单个子代理上下文内留余量完成；装不下回 [`to-plan`](../../to-plan/SKILL.md) 重拆切片，不缩减验证或拆散评审。

1. 同步默认分支并固定根 base：`git merge-base origin/<default> <集成分支 head>`，以完整 diff 取证。
2. 实跑 Plan 认领的全部 `E2E/FT/PBT`（含完整 US 的 Live 证据）；行为绿后仅对集成新增或受集成影响的实质代码执行 [`unslop (code)`](../../unslop/references/code.md) 并复验；运行仓库自有契约门禁（或独立 `ssot-lint readiness --verify-implementation`）及基于根 base 的确定性门禁；任何适用检查失败或 `NOT_RUN` 均不得进入 merge-ready。
3. 完整 diff 命中风险触发器时执行正式变异，再对照 US/AC、Contract 与实证派 **1 次**完整独立 [`code-review`](../../code-review/SKILL.md)。
4. 确认的 `blocker`/`should` 以新提交修在集成分支，不改写已合入的 Unit；产生实质代码改动后对本轮增量执行 `unslop (code)` 并复验（若生产代码、账本或杀伤变异的测试变化，以同一根 base 重跑正式变异）。
5. 获授权后开或更新根 MR（初次创建更新 Plan 的 `Root MR` 为 `!IID` 并读回），CI 与评审收口后停在 merge-ready。未声明 `Delivery carrier` 的在途 Plan 沿原拓扑收尾，不自行迁移。
