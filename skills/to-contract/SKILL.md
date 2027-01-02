---
name: to-contract
description: 把已接受的 L3、轻量合层 L2 Story 或 Contract-First 切片产出为 L4 Contract（按需类图/状态图/时序图与 `FT/PBT`）。修改 L4 设计、接口、状态机或账本时触发。
---

# To Contract

进入设计读[共享设计方法](../truth-mode/references/design-method.md)与[跨层影响核查](../truth-mode/references/impact-audit.md)。synthesis-only / seam-first：按需 `classDiagram`（仅对外 `<<seam>>`）、`stateDiagram-v2`、`sequenceDiagram` → `FT / PBT`。跨载体 `E2E-NN` 归 `docs/architecture/system-overview.md`。协议字段归口 `api/proto/` / OpenAPI；SQL归口 `schema.sql`。

## Entry gate

1. **独立 L3**（有 `docs/architecture/ownership.md` 或 `modules/`）：读 `US-NNNN/AC-XX`（及 `EX-XX`）、L3 `## Seams`、按需 `docs/domain/`。缺锚点返回对应 owner。
2. **轻量合层**（有 `docs/user-story/`、无独立 L3）：从已接受 L2 进入；`L3 module`/`Seams` 可省略。路径 `docs/contracts/<slug>-contract.md` 或 `docs/contracts/<group>/<slug>-contract.md`。
3. **Contract-First**（尚无 `docs/user-story/`）：独立黑盒契约（[adoption.md](../truth-mode/references/adoption.md)）。`US-NNNN/AC-XX` 可暂缺（禁止虚构），但须 ≥1 条 `FT/PBT`、`### 不变量与禁止漂移`、`Reject:` 与 `@covers(...)`。有 Story 后升为强 `US/AC` 闭合。

## 单 Owner 与 `1 : N` 拆分

独立 L3：`docs/contracts/<module>/<slug>-contract.md`，头部唯一 `L3 module`；否则 `docs/contracts/<slug>-contract.md`。**一独立聚合 / 一正交状态机 / 一独立协议栈 = 1 份契约**；转发碎片并入所属子系统。同一事务边界、同一 canonical state 或共享状态闭集可共用；同进程/同部署/文件少不构成合并依据。`FT/PBT` 须可独立收集运行；跨契约引用写 `<slug>/FT-NN`。

## 三节极简契约结构（`Contract shape`）

1. **`## 1. 契约边界`**：`Contract slug`、`Non-goals`、`Implementation freedom`；独立 L3 另必填唯一 `L3 module` 与 `Seams`。禁止手写 `Source packages` 与 `User Story acceptance`。业务状态、错误分类码与协议字段保持闭集；诊断日志可追加排障字段。失败语义：用户文案归 L2，领域归因与恢复归 L3，L4 仅拥有技术错误码、typed error 与传输映射；不补造占位零值错误对象；细粒度错误不在透传/流式边界重映射；已发布码值/序号不可漂移。`### 不变量与禁止漂移` 非空，每条一句可判定黑盒不变量；禁写源码路径或 `Test*` 函数名。
2. **`## 2. 设计图`**：`### 类图` 只画对外 `<<seam>>` / `<<interface>>`、`<<enumeration>>` 与边界值对象。`### 状态图` 仅同时满足跨事件持久化、同事件异态异果、非法转换显式拒绝时绘制。`### 时序图` 仅跨边界异步竞态、多步协作与故障恢复；每个 `alt`/`critical` 须由 `FT` 认领。严禁 `### 存储模型` 或 `erDiagram`。
3. **`## 3. 验证账本`**：测试以 `@covers(<slug>/FT-NN)` / `@covers(<slug>/PBT-NN)` 反向认领。禁物理 `Test` 列与 `### E2E`。`### FT` `| ID | Seam 与上游锚点 | 规则与防线 |`，必填 `Reject: <被拦截的具体错误实现>`；每个 `<<seam>>` 与 `alt`/`critical` 至少 1 行 `FT`。`### PBT` `| ID | 不变量锚点 | ForAll | Hold |`，状态机/编解码/幂等/并发按需（[pbt-toolchains.md](references/pbt-toolchains.md)）。**账本场景准入（防假想合成膨胀）**：按[场景推导与爆炸半径边界](../truth-mode/references/design-method.md#场景推导与爆炸半径边界)收敛；`Reject:`/`ForAll` 服从真实外部入口可达性与已接受上游不变量；常规模块单故障预算（禁无契约依据的 `≥3` 重独立故障叠加或微秒级相邻调用间外部突变注入）。全仓 `docs/` 严禁源码路径字面量（含 `<path>:<line>`）与 `Test*` / `test_*`。

`.qnt`/`.lean` 时单跳 [formal-methods.md](references/formal-methods.md)。

## 闭环与独立设计评审（`Design completion`）

有 `docs/user-story/` 时，账本至少锚定 1 个真实 `US-NNNN/AC-XX`；每个被引用 `AC` 至少被 1 行非 `design_blocked` 的 `FT/PBT` 证明；适用 `EX-*` 同行须含所属 `US-NNNN/AC-NN`。设计阶段严禁改生产或测试代码，严禁空壳/无断言桩（`legacy_unclaimed_allowlist` 按 [project.md](../truth-mode/references/project.md)）。机械检查后按 [`code-review`](../code-review/SKILL.md) 派发 **1 次**独立高阶评审。上游缺陷单级返回（有独立 L3 回 [`to-architecture`](../to-architecture/SKILL.md)，否则回 [`to-story`](../to-story/SKILL.md)）。交付修订按 [`ship-workflow` SSOT MR](../ship-workflow/references/submit.md#ssot-mr改动-l1l4-设计文档) 产出变更图。Human review 后交 [`to-plan`](../to-plan/SKILL.md) 或单 Unit 直入 [`implement`](../implement/SKILL.md)。

机械核对交给 `alint` + `ctl gate` / `ssot-lint`；未接入报 `NOT_RUN`。模板：[L4](templates/l4-contract/template.md)。
