# Delivery Plan / Task Validation

## 1. Ownership

- Parent Plan 只组织一次完整交付；不拥有 Contract、AC 或模块架构正文。
- Parent `Delivery DAG` 表是 Unit 动态状态与依赖的唯一事实源；每个 Unit（无论建 Child Task 还是写在父票 Unit brief）必须携带完整自洽的 `Context Pack`（Upstream & Design Anchors、Codebase Anchors、Locked Decisions & Specs、Redlines & Non-goals），确保零聊天历史的跨机 Agent 可零猜测执行，但不重复抄写动态 DAG 进度。
- MR/CI/Ops 保存当次运行输出；不生成治理 Evidence 对象。

## 2. Design-before-DAG gate

创建 Delivery DAG 前必须同时成立：

1. 相关模块已在 `ownership.md` 登记并拥有 module architecture page；
2. 涉及的模块 `## Seams` 接缝级双向闭合（内部 `consumes` 第 4 列为 `<peer>#<peer-seam>` 指针），跨进程流转按需有数据流图；
3. Contract 已含按需类图/状态图/时序图与 `FT/PBT` 账本；
4. 契约 `FT/PBT` 账本锚定的每个 `US-NNNN/AC-XX` 都由有效 `FT/PBT` 覆盖，全仓无孤儿 AC，每个 `<<seam>>` 类至少一行正向 FT；
5. 契约结构与锚点核对通过（若已接入 Tier 3 `ssot-lint`，运行 `ssot-lint contract <contracts>`）；
6. Human 已评审设计语义、跨模块 seam 与边界。

结构检查不能代替第 2、6 项的语义评审。任一项缺失时保持 draft，不启动 Unit。

## 3. Scale gate 与 Unit shape

- 依 [Unit 拆分规则](../../SKILL.md)，单个完整闭环不拆票；确有共享接缝阻塞时才设置 `U-00`。
- 强耦合模块可同 Unit。修改 `<<seam>>` 时同步迁移全部调用方并删除旧 API。实现与认领测试不能分给不同 Unit。
- 每个 Unit 至少认领一项 `<contract>/(FT|PBT)-NN`。`Regression checks` 仅用于复跑，不算认领。
- 计划确认单个子代理凭本 Unit 的自洽 `Context Pack` + 仓库可在一次上下文内完成完整闭环（预算由宿主模型与消费仓库 `AGENTS.md` 决定），含取证和返工；零聊天历史的新机器不需要回溯原会话即可零猜测执行。根 MR 的完整 Review 同样预留余量。
- 同波次（无相互 `Depends on`）的 Unit 的 `Write surface` 路径前缀不得重叠，认领的
  `<contract>/(FT|PBT)-NN` 不得重叠。
- 依赖只来自真实先后关系；DAG 不得有环。不先写全链路 fake 再逐个替换，按依赖顺序直接交付真实实现。

## 4. Publication

发布前人工或由评审检查 DAG 无环、同波次 `Write surface` 与认领 `FT/PBT` 互斥、`Target` 指向一致，以及每个 Unit 的 `Context Pack` 满足冷启动跨机自洽（无隐含交互细节、现网锚点或红线遗留在原会话）。

发布后通过原生 CLI 与 Git ancestry 实时核对前沿：

```bash
glab issue view <parent-iid> -F json   # 或 gh issue view <parent-iid> --json body,state
glab mr view <mr-iid> -F json          # 或 gh pr view <pr-num> --json state,baseRefName,headRefOid,mergeStateStatus
git merge-base --is-ancestor <unit-merge-sha> <target-branch>
```

Unit MR 合入各自 target 且 Git commit ancestry 可达后才解锁后继；根 MR 包含所有 Unit 合入提交且进入默认分支后，`CARRIER` 才显示 `delivered`。该状态只证明 Git 集成，不替代 [实施验收](../../../implement/SKILL.md)。

## 5. Unit start

每次首次开工、resume、rebase 或依赖合入后重新读取 Parent 当前正文、target head、Contract/module 当前
内容、依赖 MR 与当前实际写面和调用方影响。若 owner、接口、依赖或 target 已改变，先重新验证受影响切片。

## 6. Failure routing

| Failure | Action |
|---|---|
| 编译、lint、普通 test failure | 留在当前 Unit，按 Contract 修实现 |
| 当前实现遗漏或 wiring 错误 | 留在当前 Unit，补实现/接线并重验 |
| 账本断言无法同时满足 | 当前 Unit 与必要后继停止，回 `to-contract` |
| Contract 与模块 Seams 冲突 | 返回 L3 owner |
| L3 无法满足 `US-NNNN/AC-XX` | 返回 L2 owner |
| Harness false result | 修 Harness/gate，只让依赖该 observation 的推进停止 |
| 环境/权限/宿主不可用 | 报 environment error，只停止相关验证 |

## 7. Done

Unit Done 要求实际 MR diff、认领的局部检查与 read-back 均完成。明确要求在根 MR 实跑的集成检查仍属交付范围。Plan Done 还要求：

1. 所有 Unit 已合入声明 target；多 Unit 时根 MR 汇聚全部 Unit，完整功能 Review 和验证通过后进入默认分支；
2. 真实 production entrypoint 使用真实配置启动，业务终态 readback 通过；
3. 静态、行为、系统三层命令和结果已报告；
4. SSOT impact audit 无未处理断链。

单元测试全绿或 Harness 自测通过，都不能单独证明 Plan 完成。
