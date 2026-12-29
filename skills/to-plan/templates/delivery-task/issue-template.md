# Implementation Task: <unit result>

Parent: `#<plan-iid>` · Unit: `U-XX`

> 动态进度与依赖以 Parent `Delivery DAG` 的 `U-XX` 行为单一事实源（不在此重复维护进度表）；下方 Context Pack 必须包含**零聊天历史的新机器冷启动所需的全部上下文**，确保异地 Agent 仅凭本票 + 仓库即可零猜测闭环（预算由宿主模型与消费仓库 `AGENTS.md` 决定）。

## Context Pack (Self-Contained)

- **Upstream & Design Anchors**：`<关联业务 Issue / L2 UX 定稿原型 docs/design/UX-NN（或外部定稿评论锚点） / L2-L4 Contract 与 DESIGN.md 路径>`
- **Codebase Anchors**：`<现网已有文件、符号、RPC/Schema 与必须复用的既有模块/投影函数，避免新机器重复摸底>`
- **Locked Decisions & Specs**：`<评审已锁定但落在 L4 Implementation freedom 内的交互/视觉细则、文案口径、以及明确的一期 vs 后续分期裁剪边界>`
- **Redlines & Non-goals**：`<明确禁改范围与工程红线，如不得重写既有状态机、设计 Token/lint 红线、接口/命令 1:1 校验等>`

## Verification

| Layer | Command / flow | Pass condition |
|---|---|---|
| Static | `<build/type/lint 命令，含受影响目标平台交叉编译与按变更验证适用的模块层序门禁（未接入时报 NOT_RUN）>` | exit 0 |
| Behavior | `<原生 runner 执行认领的 FT/PBT path :: Symbol>` | 账本断言通过，PBT 零反例 |
| Live / E2E | `<契约 E2E-* 入口或真实表面>` | 从真实入口读回的业务终态满足验收条件 |

## Done

- [ ] 写面未越出 Parent 中本 Unit 的 `Write surface`，或越界已返回设计 owner
- [ ] 本 Unit 认领的局部检查通过；只有必须在汇合后才能执行的集成检查交根 MR 实跑
- [ ] MR source/target/head 与 pipeline 已回读，并回写 Parent `Delivery DAG` 状态
- [ ] 失败、跳过与环境限制已如实报告
