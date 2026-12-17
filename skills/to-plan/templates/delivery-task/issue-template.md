# Implementation Task: <unit result>

Parent: `#<plan-iid>` · Unit: `U-XX`

本 Task 只是指针。Modules、Write surface、Contract checks、Regression checks、Depends on 和 Target 以 Parent `Delivery DAG` 的 `U-XX` 行为准。Agent 默认直接用该行派发，不建 Child Issue。任务 brief 限定必要读取和验证范围，确保单个子代理在一次上下文内完成含返工的闭环（预算由宿主模型与消费仓库 `AGENTS.md` 决定）。

## Verification

| Layer | Command / flow | Pass condition |
|---|---|---|
| Static | `<build/type/lint 命令，含受影响目标平台交叉编译与按变更验证适用的模块层序门禁（未接入时报 NOT_RUN）>` | exit 0 |
| Behavior | `<原生 runner 执行认领的 FT/PBT path :: Symbol>` | 账本断言通过，PBT 零反例 |
| Live / E2E | `<契约 E2E-* 入口或真实表面>` | 从真实入口读回的业务终态满足验收条件 |

## Done

- [ ] 写面未越出 Parent 中本 Unit 的 `Write surface`，或越界已返回设计 owner
- [ ] 本 Unit 认领的局部检查通过；只有必须在汇合后才能执行的集成检查交根 MR 实跑
- [ ] MR source/target/head 与 pipeline 已回读
- [ ] 失败、跳过与环境限制已如实报告
