---
name: to-plan
description: 把已接受的 L4 Contract 与 L3 seam 组织为 Delivery Plan 与原子 Unit。用户要求拆计划、拆票、定依赖或发布实施计划时触发；不重新设计，不写产品代码。
---

# To Plan

## Authority and inputs

先读 [`truth-mode`](../truth-mode/SKILL.md) 及其项目绑定、[`ship-workflow`](../ship-workflow/SKILL.md) 和 [Plan/Task 标准](templates/delivery-task/validation.md)。不可读则在第一个写操作前停止。业务、角色和平台从绑定获取。[`engineering-principles`](../engineering-principles/SKILL.md) 与 [`engineering-playbooks`](../engineering-playbooks/SKILL.md) 为可选归档（opt-in），热路径不强制加载。

输入是明确的 Contract 范围、L3 seam/拓扑和交付切片。仅多 Unit、前置底座 `U-00` 或 `Autopilot-stack` 根 MR 树时创建 Parent Plan。已有 Plan 时读当前 Parent/Children/MR/阻塞并增量修正；不重复建票。模糊需求回设计 owner。未接受 Contract 只可整理不可运行草案。读 [接线声明](../truth-mode/references/seam-wiring.md) 派生真实依赖；声明缺失先返回设计。

## Establish the baseline

1. 读 target、Contract（`E2E/FT/PBT`）与直接 L3 约束；确认 Human review 已接受，基线已生效。
2. 核对 `E2E/FT/PBT → <module>#<seam> + US-NNNN/AC-XX` 与 `classDiagram <<seam>>` 闭环（接入则跑 `make contract-check` 或 `ssot-lint contract <paths>`）。证明缺失返回 `to-contract` 或真正上游。
3. 按 [GitLab 交付拓扑](../ship-workflow/references/milestone-integration.md) 判定 **单 Unit 免 Plan 直认领（`Plan-Free Single-Unit Direct`）**：无前置 `Depends on`、无需 `U-00` 的单个内聚 Unit（`Autopilot-full`）时，**不新建 Parent Plan Issue**，在业务/任务 Issue 声明 `Modules`、`Write surface` 与认领的 `<contract>/(FT|PBT)-NN` 或 `E2E-NN`，转入 [`implement`](../implement/SKILL.md)。仅多 Unit、`U-00` 或 `Autopilot-stack` 才建 Parent Plan。设计接受、计划发布、代码开工分别授权。
4. 设计或模块边界缺陷只能切换 [`to-contract`](../to-contract/SKILL.md)（必要时由其切 `to-architecture`）。不得在 Plan 放宽契约、重分配 owner 或伪造依赖。

计划阶段只验证 DAG、依赖、写面互斥与 Contract 结构。机械核对交给 `alint` + `ctl gate` / `ssot-lint`。

## Compose the plan

1. **按原子改动、并发写面和上下文拆分。** 对照 L3 `## Seams` 与 L4 图，同一不变量或事务中的实现及认领测试进一个 Unit。替换内部接口时同一 Unit 迁移全部调用方并删除旧接口。单内聚 Unit 且无 `U-00` 时不拆票。仅当多个 Unit 需要尚未具备的共享接缝时设 `U-00`；底座交付真实类型、接缝、Owner 实现和自身测试。写面互斥模块可并行；共享组合根只有一个写者。每个 Unit 须由单个子代理在一次上下文内完成（预算由宿主模型与消费仓 `AGENTS.md` 决定）；超限先缩小无关读取，再沿真实接缝重拆。认领测试与改动同 Unit。须汇合才能跑的检查由根 MR 收口；禁止 fake/跳过冒充通过。Review、mutation 与同一功能测试不是独立实施 Unit。
2. **账本认领 + `Write Surface Disjointness`**，不绑定“1 Unit = 1 Carrier”。`Delivery DAG` 列：`Modules`（`1..N`）+ `Write surface` + `Contract / checks`（`<contract>/(FT|PBT)-NN`；跨载体 `E2E-NN` 由根 MR Live 证据兑现）+ `Regression checks`（只运行不认领）。同波次（无相互 `Depends on`）两 Unit 的 `Write surface` 前缀与认领的 `<contract>/(FT|PBT)-NN` 严禁重叠。覆盖按 `ledger - claimed` 自动推导。`Contracts:` 下顶格列表项声明本 Plan 实现范围；只读回归契约不计入延后项。
3. Parent `Delivery DAG` 最后一列为 `Track (!MR or #Child)`，为状态/依赖/覆盖的单一事实源。每个 Unit 必须自洽，零聊天历史可执行，必含：**Upstream & Design Anchors**（业务 Issue、`docs/design/UX-NN` 或定稿原型/截图评论、L2–L4 Contract 与 `DESIGN.md`）；**Codebase Anchors**（现网文件、符号、RPC/Schema 与须复用模块/函数）；**Locked Decisions & Interaction/Visual Specs**（L4 `Implementation freedom` 内已锁定交互/视觉/文案，以及一期 vs 二期裁剪）；**Redlines & Non-goals**。
4. **MR 树**：`Design baseline.Target` 为集成分支和基线。`Delivery carrier` 指向完整 US/功能及唯一根 MR；未开根 MR 写 `none`。子行 `Target` 可指向父 Unit 分支，留空继承。`Depends on` 是实施依赖。只有根 MR 指向默认分支。依赖 Unit 的合入提交须先到达后继 target。子 MR 指向父 Unit 分支时，子 Unit 不得等待该父 Unit；需要父先合入时，后继从已含父提交的集成分支开工。

发布前确认 DAG 无环、同波次写面/认领互斥、目标分支一致，且每个 Unit 可零猜测执行。只处理会改变切分、依赖、`Write surface` 或验证的未知；仓外演练不进生产。若须改业务合法性、owner 或公开契约，停计划回设计。探索见可选归档 [`prototype`](../engineering-playbooks/playbooks/prototype.md)（opt-in）。

## Publish and return

在已有授权内发布。仅请求草案时不写远端。模板：[Parent Plan](templates/delivery-plan/issue-template.md)、[Child Task](templates/delivery-task/issue-template.md)（仅跨人异步派单确需 `#Child`）。发布后 read-back，用 `glab`/`gh` 与 `git merge-base --is-ancestor` 核对 live frontier。Unit 仅当 MR 已合入声明 target 且合入提交可追溯时解锁后继。`delivered` 只证明根 MR 含全部 Unit 且已进默认分支，不代表 E2E 或业务验收。Unit preflight 归 [`implement`](../implement/SKILL.md)。交回 Parent/Children 链接、target、Contract 引用、frontier、阻塞与未执行动作。不复制 AC/Contract，不新建仓内 plan 文件或 Evidence 库。仅用户已授权实施时进入 `implement`；否则计划发布即完成边界。
