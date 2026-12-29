---
name: to-plan
description: 把已接受的 L4 Contract 与 L3 seam 组织为 Delivery Plan 与原子 Unit。用户要求拆计划、拆票、定依赖或发布实施计划时触发；不重新设计，不写产品代码。
---
# To Plan

## Authority and inputs

先读取 [`truth-mode`](../truth-mode/SKILL.md) 及其指向的项目绑定、
[`ship-workflow`](../ship-workflow/SKILL.md) 和
[Plan/Task 标准](templates/delivery-task/validation.md)。它们是必需依赖；不可读
时在第一个写操作前停止。项目业务、角色和平台从绑定获取，不写入本 Skill。

拆分 Unit、安排验证顺序或处理共享写面前，按 [工程原则](../engineering-principles/SKILL.md)
加载命中的跨任务原则；不据此改变已接受 seam、DAG 所有权或发布授权。

输入是明确的 Contract 范围、相关 L3 seam/拓扑和目标交付切片。仅多 Unit 拆分、存在前置底座 `U-00` 或走 `Autopilot-stack` 根 MR 树时创建 Parent Plan；已有 Plan 时读取当前 Parent、Children、MR 和阻塞关系，增量修正实际缺口，不按“最新文件”猜目标、不重复创建票据。
仅有模糊需求时回对应设计 owner；仅有未接受 Contract 时可以在当前对话或获准 Issue 中整理
不可运行的草案，但不能发布 runnable Children 或伪造设计批准。

读取 Contract 的 [接线声明](../truth-mode/references/seam-wiring.md) 派生真实依赖与接缝边界；声明缺失先返回设计，不让 Unit 自造接口。

## Establish the baseline

1. 读取当前 target、Contract（`E2E/FT/PBT` 账本）与直接 L3 约束；确认设计语义已获 Human review，基线已按项目规则生效。
2. 核对 `E2E/FT/PBT → <module>#<seam> + US-NNNN/AC-XX` 与 `UML classDiagram <<seam>>` 闭环（仓库接入 `make contract-check` 或独立 `ssot-lint contract <contract paths>` 时实跑验证）。所需证明缺失时返回 `to-contract` 或真正上游，不以 Plan 补业务/接口决定。
3. 按 [GitLab 交付拓扑](../ship-workflow/references/milestone-integration.md) 确定交付路径与 **单 Unit 免 Plan 直认领（`Plan-Free Single-Unit Direct`）**：当交付范围收敛为无前置 `Depends on`、无需共享底座 `U-00` 的单个内聚 Unit（`Autopilot-full`）时，**不新建独立 Parent Plan Issue**，直接在业务/任务 Issue（或已授权任务说明）中声明 `Modules`、`Write surface` 与认领的 `<contract>/(FT|PBT)-NN` 或 `E2E-NN`，直接转入 [`implement`](../implement/SKILL.md)。仅同一 US 或功能需要多 Unit 拆分、前置底座 `U-00` 或 `Autopilot-stack` 根 MR 树时，才创建 Parent Plan。设计接受、计划发布和代码开工分别授权。
4. 设计或模块边界缺陷必须且只能切换到直接上一层 [`to-contract`](../to-contract/SKILL.md)（必要时由其切换 `to-architecture`），通过上游语义验收后再返回；不得在 Plan 中放宽契约、重分配 owner 或伪造依赖。

计划阶段只验证 Plan DAG、依赖、写面互斥与显式 Contract 结构，不提前执行生产测试。每个 Unit 的证明目标由任务类型决定，实际检查由[变更验证](../implement/references/validation.md)按改动面、认领账本和风险触发器选择。

## Compose the plan（从深模块与 UML 图入手：先做功能 Owner 底座，再扇出并发模块）

1. **按原子改动、并发写面和上下文拆分。**
   - 对照 L3 `## Seams`、L4 类图、状态图和时序图，先把同一不变量或事务中的实现及认领测试放进一个 Unit。替换内部接口时同一 Unit 迁移全部调用方并删除旧接口。单个内聚 Unit 能完成全部交付且无前置 `U-00` 时，不拆多票、不建 Parent Plan，直接按上文免 Plan 直认领进入 `implement`。
   - 只有多个 Unit 确实需要尚未具备的共享接缝时才设置阻塞底座 `U-00`。底座交付真实类型、接缝、Owner 实现和自身测试，不交空壳。围绕稳定接缝把写面互斥的模块并行派发；共享组合根只有一个写者。只登记真实依赖。
   - 每个 Unit 必须由单个子代理在一次上下文内完成（预算由宿主模型与消费仓库 `AGENTS.md` 决定），包括规则与设计读取、实现、验证输出、调查、返工和交接。任务 brief 定位必要读面、写面、检查入口及日志范围，预留余量。预计超限先缩小无关读取，再沿真实接缝重拆；若发生压缩，返回 Plan 重新评估切分。完整功能 Review 也按该上限预留余量；装不下就调整交付切片，不缩减验证或拆散完整 Review。
   - 认领的测试实现与改动同 Unit。各 Unit 执行能在自身 target 验证的认领检查；需要汇合才能真实运行的检查明确由根 MR 收口，不能用 fake 或跳过冒充通过。Review、mutation 和同一功能的测试不是独立实施 Unit。
2. **解绑“1 Unit = 1 Carrier”，改为“账本认领（`E2E/FT/PBT`）+ 物理写面互斥（`Write Surface Disjointness`）”**：
   - `Delivery DAG` 表使用 `Modules`（可填 `1..N` 个耦合 L3 模块）+ `Write surface`（物理目录/文件列表）+ `Contract / checks`（认领的 `<contract>/(FT|PBT)-NN`；L3 跨载体 `E2E-NN` 不在 Plan 认领，由根 MR 的 Live 证据兑现）+ `Regression checks`（只运行不认领的 `<contract>/(FT|PBT)-NN`）。
   - **同波次并行互斥（`principle-separate-before-serializing-shared-state`）**：无相互 `Depends on` 依赖而可同波次并行的两个 Unit，其 `Write surface` 路径前缀与认领的 `<contract>/(FT|PBT)-NN` 严禁重叠。
   - **覆盖自动推导**：契约覆盖核算按 `ledger - claimed` 自动推导（不在 Parent 手工维护第二份覆盖台账）；`Contracts:` 下顶格列表项声明本 Plan 的实现范围，只读回归契约不计入本 Plan 延后项。
3. **单表状态源 + Unit 全量自洽上下文（Cross-Machine Self-Contained Context）**：
   - Parent Plan 的 `Delivery DAG` 表最后一列为 `Track (!MR or #Child)`：DAG 状态、依赖与覆盖以父票单表为单一事实源，不在子票重复抄写动态进度。
   - **硬要求：每个拆出的 Unit（无论建 `#Child` 还是写在父票 Unit brief）必须包含冷启动新机器所需的全部上下文**，确保零聊天历史的异地 Agent 仅凭本票 + 仓库即可零猜测执行，必含 4 块：
     1. **Upstream & Design Anchors**：关联业务 Issue、L2 UX 定稿原型（`docs/design/UX-NN`，若无则回退到评审定稿原型/截图评论锚点）、L2–L4 Contract 与 `DESIGN.md` 路径；
     2. **Codebase Anchors**：现网已有文件、符号、RPC/Schema 与须复用的模块/函数（避免新机器重复摸底）；
     3. **Locked Decisions & Interaction/Visual Specs**：评审已锁定但落在 L4 `Implementation freedom` 的交互/视觉细则、文案口径，以及明确的一期 vs 二期裁剪边界；
     4. **Redlines & Non-goals**：明确禁改面与工程红线（如不得重写既有状态机、设计 Token/lint 红线、前后端命令 1:1 校验等）。
4. **声明 MR 树。** `Design baseline` 的 `Target` 是集成分支和基线。`Delivery carrier` 指向完整 US 或功能及唯一根 MR；尚未开根 MR 时写 `none`。子行可用 `Target` 指向父 Unit 分支，留空继承集成分支。`Depends on` 是实施依赖，不从 MR target 推断。只有根 MR 指向默认分支。
   - 依赖 Unit 的合入提交必须先到达后继的 target。若子 MR 指向父 Unit 分支，子 Unit 不得直接或间接等待该父 Unit 完成，否则两者互等。需要父 Unit 先合入时，后继应从已包含父提交的集成分支开工。

发布前对照上述规则逐项自检 DAG 无环、同波次写面/认领互斥、目标分支一致，以及**每个 Unit 在零聊天历史的新机器上仅凭本票 + 仓库即可零猜测执行（无隐含口头上下文遗留在当前会话）**。

## Resolve planning uncertainty

只处理会改变 Unit 切分、依赖、`Write surface` 或验证的未知。有用时采用 prototype 的问题优先方法，在仓库外临时位置演练执行顺序或验证拓扑；明确问题、输入、观察和结论。原型不进入生产，也不证明真实系统通过。若结论需要改变业务合法性、owner 或公开契约，停止受影响计划并回设计。

## Publish and return

在已有授权范围内发布，不重新索取已明确给出的同一授权。仅请求草案时交回可评审草案，不写远端；否则复用模板：

- [Parent Plan](templates/delivery-plan/issue-template.md)
- [Child Task](templates/delivery-task/issue-template.md)（仅在跨人异步派单确需 `#Child` 时使用）

发布后完整 read-back，直接通过宿主原生 Issue/PR/MR CLI（`glab` / `gh`）与 `git merge-base --is-ancestor` 核对 live frontier（若消费仓自有 `make plan-check` 可一并运行）：Unit 只有在 MR 已合入声明的 target，且合入提交可由 target 或已汇聚的根分支追溯时，才可解锁后继。`CARRIER` 单列根 MR 状态；`delivered` 只证明根 MR 包含所有 Unit 且已进入默认分支，不代表 E2E 或业务验收。

## Command surface

Plan DAG 编排直接基于原生 Issue/PR/MR 与 Git ancestry，不再要求消费仓接入专门的插件 Plan CLI。集中式 readiness 的 Foundation、Probe、Evidence、Unit preflight 与
review/SHA 协议不属于本 Skill Scope，不复制、不保留转发壳：Unit preflight 归
[`implement`](../implement/SKILL.md)，证据与设计验证归对应 owner skill。

交回 Parent/Children 链接、当前 target、Contract 引用、可执行 frontier、已知阻塞与未执行动作。
正文不复制 AC/Contract，不新建仓库内 plan 文件或 Evidence 状态库，也不新增 review record、
evidence JSON 或 SHA currentness 手稿。脚本通过不等于语义接受、真实编译、production E2E 或 merge
授权。只有在用户已授权实施时才进入 [`implement`](../implement/SKILL.md)；否则计划发布即是本
Skill 的完成边界。
