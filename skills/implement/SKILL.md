---
name: implement
description: 执行已接受 L4 设计下的 Delivery Plan 或单个 Unit，按 Red-first 落地 `E2E/FT/PBT`、收绿并跑确定性门禁，推进到可交付状态（`code-review` 与 `unslop` 独立于本 skill，完成后交由用户按需选择或由外层编排执行）。不用于设计或拆计划。
---

# Implement

参考 Matt Pocock `implement-spec`/`implement`（task-graph frontier + 隔离执行 + context pointers）。本仓库把模型落到 Unit 与原生 Issue/PR/MR：授权、交付拓扑与状态语义归 [`ship-workflow`](../ship-workflow/SKILL.md)，harness 不自动 merge。宿主不支持隔离执行时顺序推进并保持同样写面边界。

## Authority and entry

已从 [`truth-mode`](../truth-mode/SKILL.md) 路由进入时无需重读；仅在进入提交/PR/MR 写操作时读 [`ship-workflow`](../ship-workflow/SKILL.md)。[`engineering-principles`](../engineering-principles/SKILL.md) 与 [`engineering-playbooks`](../engineering-playbooks/SKILL.md) 为 opt-in 归档，开工前不预读；仅当用户点名时再打开。

- **定位输入**：必须定位到具体 Unit/Task 与有效 Contract 路径（无“省略即全仓审计”默认路径）。单 Unit 免 Plan 直认领（见 [`to-plan`](../to-plan/SKILL.md#establish-the-baseline)）跳过 Parent Plan 与 `plan frontier`；多 Unit Parent Plan、MR 树或 `plan=<iid>` guided 模式单跳读取 [plan-orchestration.md](references/plan-orchestration.md)。
- **无契约旧仓 / 极简任务**：尚无 `docs/contracts/` 的存量小修或排障，按 [全场景渐进接入指南](../truth-mode/references/adoption.md) 先立单份 Contract-First 契约再入本 Skill。专项排障剧本 [`bug-fix`](../engineering-playbooks/playbooks/bug-fix.md) 仅在用户点名时 opt-in。
- **开工与 resume 核对**：重读当前 target、Contract/FT、直接 L3（若有）、依赖 MR/CI 与阻塞关系；按 workflow 建分支并 read-back，记录已有 dirty paths 与本 Task 写面，不覆盖他人改动。

## Preflight & delegation

- 开工前读 Contract 的[接线声明](../truth-mode/references/seam-wiring.md)与三节契约（仓库接入独立 `ssot-lint` 时可跑 `ssot-lint readiness [--check <ID> ...] <contract paths...>` 做设计预检）。
- 代码与测试落地后收口阶段按项目门禁核验 `@covers(...)` 真实非空壳断言与反假绿（接入 `ssot-lint` 时跑 `ssot-lint readiness --verify-implementation [--check <ID> ...] <contract paths...>`）。
- **仓库 Lint 与代码质量预检**：写代码或派发子代理前，按受影响语言与写面识别仓库已配置的 lint 与代码质量规则——排查 `AGENTS.md` / 项目门禁文档、`Makefile` / CI 的 lint 与 `quality-changed-check` 等目标，以及语言/质量配置（如 `.golangci.yml`、`pyproject.toml`/`ruff.toml`、`eslint`/`oxlint`/`stylelint`、`clippy`/`Cargo.toml`、`ast-grep`、`lizard`/`jscpd` 复杂度与重复率配置、注释与层序检查）。提炼精简的**硬约束摘要**随 brief 透传：关键规则、显式数值阈值（圈复杂度、函数 NLOC、参数个数、嵌套深度、单文件长度、重复率、覆盖率、注释规则等）、配置文件路径指针与受影响面可执行命令（不整篇粘贴配置文件）；若仓库未配置，显式标注“无额外仓库 lint/质量配置”，不凭空造规则。
- 委派实现子代理前，读取 [`worker.md`](../truth-mode/worker.md) 与 [`contract-coder`](references/personas/contract-coder.md) 全文：把 `worker.md` 全文贴在 brief 开头，再原样传 `contract-coder` 全文、resolved scope、`Contract/E2E/FT/PBT/EX` 指针以及上述**仓库 Lint 与代码质量规则摘要（规则、数值阈值、配置路径指针与受影响验证命令）**（对齐 `worker.md`“brief 门槛即全部门槛”），并把“按复用、质量、效率交回应用数与跳过数”写成交付项。

## Small implementation loop & 三层 Proof

- **Red-first 反假绿**：写入前查既有实现与最近测试，优先增强断言或扩展用例；认领的 `E2E/FT/PBT` 先落地并附单行 `@covers(...)` 反向认领，确认因目标行为缺口变红后再写生产代码。拒绝空函数体、无断言/常量断言/无条件跳过或缺少四语言 `PBT` 原生锚点的假实现。不修改或弱化未认领冻结断言。
- **改测试反问生产前提**：凡为修绿 CI 或测试而修改既有测试的时钟、顺序、重试、超时、跳过逻辑或删除断言，必须先显式证明生产路径在同等时钟偏差、并发竞态或乱序下不失效；否则不得以改测试收绿，必须回修生产实现。
- **逐问题回归闭环**：把本次已验证的问题逐项登记为回归条目。每个条目都必须绑定至少一个可区分的自动化用例，保留修复前能复现原失败信号的 RED 证据，修复后通过同一断言，并覆盖对应的正常路径或恢复路径。不能用一个笼统的通过断言代替多个问题，也不能把无法复现的现象标成已修复。
- **三层实证（按[变更验证](references/validation.md)选层，风险触发器不得豁免）**：
  1. **Static**：编译（含受影响平台交叉编译）、类型检查、lint 与[变更验证](references/validation.md#gate-命令清单)适用门禁（接入 `ssot-lint` 时含 `ssot-lint readiness --verify-implementation`，未接入报 `NOT_RUN`）；
  2. **Behavior**：原生 runner 实跑 `@covers` 认领测试（每条精确 `pass` 且 `skip == 0`）；
  3. **Live / E2E**：触及 UI、进程生命周期或网络面时，在真实运行表面取得实测输出/截图证据（`Green mocked tests ≠ 真实可用`）。
- 契约含 `.qnt` 或 `.lean` 时，其 `@replay`/`@traces` 或 `@conformance`/`@vectors`（现场生成禁止手改）与模型同变更入库并跑对应形式化门禁（细则见 [`to-contract` formal-methods](../to-contract/references/formal-methods.md)）。需本地自检或排查漂移时读 [harness-checkpoints.md](references/harness-checkpoints.md)。

## Design defects and boundaries

源码、proto/schema、测试与 CI 是实现事实，不是第五层 SSOT；与 Contract 冲突先判 implementation drift。发现 L4/L3 冻结设计缺陷时停止受影响 Unit 并单级向上移交（[`to-contract`](../to-contract/SKILL.md) / [`to-architecture`](../to-architecture/SKILL.md)）；唯一例外是满足[单 Unit 直通快车道](../ship-workflow/references/milestone-integration.md#autopilot-full-direct-to-default-branch)全部准入条件且获用户显式授权混合写面，方可在同 Direct MR 协同交付非弱化 Contract 与代码（收口跑 `readiness --verify-implementation` 并在 `code-review` 核查契约防弱化）。

## Unit 生命周期与收口位置

交付路径由 [milestone-integration.md](../ship-workflow/references/milestone-integration.md) 决定：Direct MR 在自身完成确定性门禁与正式变异；声明 `Delivery carrier` 的 MR 树只在根 MR 执行完整 diff 的正式变异与集成收口（见 [plan-orchestration.md](references/plan-orchestration.md#3-根-mr-收口声明-delivery-carrier-的-mr-树)）。`implement` 内部不内嵌 `unslop` 与 `code-review`，两者统一解耦为独立步骤。含实质源码差异的 Unit 依序执行：

1. **Red-first**：落地认领检查并观测因行为缺口变红。
2. **行为层收绿**：写最小生产实现，跑绿认领的 `FT/PBT` 与可在当前 target 实跑的 `E2E`。
3. **复跑受影响检查**：重跑认领测试与编译（含受影响平台交叉编译）。
4. **确定性门禁**：语言现代化（仓库提供时如 `go fix` 跑至不动点，冲突回退）、开工前识别的仓库 lint 与代码质量门禁（如语言原生 linter、`quality-changed-check` 复杂度/重复率/覆盖率、已配置的注释与层序检查）以及[变更验证](references/validation.md#gate-命令清单)命中的其它门禁（接入 `ssot-lint` 时含 `ssot-lint readiness --verify-implementation`，未接入报 `NOT_RUN`）；Direct 路径命中风险触发器时满足正式变异门禁（若消费仓 CI 已配置强制增量变异作业，本地默认不重复跑全量变异，交由 CI 兜底，仅对 CI 报出的 `SURVIVED` 或平台受限 `NOT_RUN` 在本地定向补跑）。
5. **收口交接（交由用户或外层编排选择后续步骤）**：`implement` 内部**不跳读或自动执行 [`unslop`](../unslop/SKILL.md) 与 [`code-review`](../code-review/SKILL.md)**，也不在内部派发评审子代理。门禁与测试全部通过后，如实汇报三层 Proof 与验证证据，交由用户按需选择下一步（进入独立 [`code-review`](../code-review/SKILL.md) 或执行 [`unslop`](../unslop/SKILL.md)）；**非平凡或核心改动的 Direct MR 进入 [`ship-workflow`](../ship-workflow/SKILL.md) 首次 push / 开 MR 前，必须先完成独立 [`code-review`](../code-review/SKILL.md) 并清零 `blocker`/`should`**，不得绕过评审直投 MR。仅当调用方显式声明外层编排已强制绑定当前 `HEAD` 的独立评审阶段时，才可由外层编排接管后续评审阶段。提交/看护与体验验收分别由 [`ship-workflow`](../ship-workflow/SKILL.md)、[`ux-acceptance`](../ux-acceptance/SKILL.md) 与 [`retro`](../retro/SKILL.md) 承接。MR 看护剧本 [babysit](../engineering-playbooks/playbooks/babysit.md) 仅在用户点名时 opt-in。

### 正式变异测试

风险触发器、生成、选测与判定规则归 [validation.md](references/validation.md#正式变异的生成选测与判定)（未接入报 `NOT_RUN`）。Direct 在自身 MR 取证，MR 树在根 MR 完整 diff 取证；`<base>` 固定本次交付起点，修复轮不改基线。当消费仓 CI 已配置强制增量变异门禁时，常规开发与首次推分支前本地默认不重复跑全量变异，统一由 CI 产出正式证据，仅在 CI 出现 `SURVIVED` 时针对受影响文件本地定向复验，或对平台约束导致 CI 报 `NOT_RUN` 的文件在对应目标平台补跑。存活变异按[判定](references/validation.md#判定)辨别并处置；实质改码后复跑受影响测试与确定性门禁。带平台约束在当前 OS 不编译的受保护文件标 `NOT_RUN`，未显式放行时返回非零 `INCOMPLETE`，绝不汇总为 `PASS`；探索复跑不得替代正式默认全量参数证据，测试改写后不得复用旧 0 存活缓存。
