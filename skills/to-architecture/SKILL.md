---
name: to-architecture
description: 把 L2 User Story 产出为 L3 深模块架构（`ownership.md`、`modules/` 4 列 `## Seams`、`system-overview.md`）与按需的领域模型（`docs/domain/`）。新增或修改模块职责、稳定接缝、不变量或运行载体归属时触发；简单项目可由用户选择跳过本层、与 L4 合并直入 `to-contract`；方法级设计与跨接缝时序归 L4。
---

# To Architecture

进入设计时使用[共享设计方法](../truth-mode/references/design-method.md)，执行[跨层影响核查](../truth-mode/references/impact-audit.md)，正文遵守 [`unslop (writing)`](../unslop/references/writing.md)。存在实质职责、接缝或模块边界取舍时，读取 [L3 架构设计方法](references/architecture-method.md)（含模块页 4 列 `## Seams` 细则与设计质量清单）；既有合理边界直接复用。

## 分层选档（参考信号，由用户决定）

本层以 **Parnas 信息隐藏、Ousterhout 深模块与显式接缝（Seams）** 为核心；DDD 领域建模（`docs/domain/*.md`、Bounded Context、ACL）只是复杂多上下文域的**可选增强**。是否需要独立 L3 或 `docs/domain/` **不作强制约束，由用户决定**：

| 档位 | 适用参考信号（仅作建议） | 产出与路径 |
| :--- | :--- | :--- |
| **轻量合层档（L3/L4 合一）** | 单进程/小工具、模块边界一眼清晰、暂无跨服务协作 | 跳过独立 `ownership.md` 与 `modules/`，直接进入 [`to-contract`](../to-contract/SKILL.md)（保留 `FT/PBT` 与 `@covers(...)`） |
| **独立 L3 架构档（默认核心）** | 存在 ≥2 个运行载体，或单进程内需隔离多个深模块与稳定接缝 | 产出 `ownership.md`、`modules/<module>.md`（4 列 `## Seams`）与按需 `system-overview.md` |
| **独立 L3 + DDD 领域档（按需）** | 存在多业务上下文术语/规则冲突，需明确 Bounded Context、ACL 与跨模块 `INV-NN` | 在独立 L3 架构基础上增补 `docs/domain/<domain>.md` |

后续项目演进时，轻量合层档可随时拆出 `ownership.md` 与 `modules/` 升级为独立 L3，原有 L4 `FT/PBT` 与 `@covers(...)` 无需重写。

## Entry gate

只接收已由 L2 User Story（`US-NNNN/AC-XX`）裁决的 `accepted` 业务语义（旧项目渐进收编时按 [全场景渐进接入指南](../truth-mode/references/adoption.md) 处理）。边界未说清先用 [`clarity`](../clarity/SKILL.md) 厘清；发现会改变 L2 的未决语义返回 [`to-story`](../to-story/SKILL.md)，不得由 L3 自创。

## 产出顺序

1. 读取相关 User Story（`US-NNNN/AC-XX` 与适用 `EX-XX`）；用户选择轻量合层档时直转 [`to-contract`](../to-contract/SKILL.md)。
2. **（按需，仅启用独立领域建模时）** 在 `docs/domain/<domain>.md` 写清 bounded context、owner、外部 canonical 边界与 `## 不变量`（非空，原子编号 `- `INV-NN`：<单条规则>`，不落表名/字段/数据库拓扑）。
3. 在 `docs/architecture/system-overview.md` 登记 `## 架构能力闭集`（按需）与成对的 `## 生产执行拓扑闭集` / `ownership.md` `## 生产组合根闭集`（组合根区分 `pure` 与 `process-module`，`pure` 的 Context 为 `-`）。
4. 在 `docs/architecture/ownership.md` 复用或登记深模块 carrier，及 `Backing Components`（仅选型与技术命名空间，无存储写 `none`）与 `External Providers`（`external:<name>` 或 `none`）；不在 L3 产表清单、字段或宏观 ER。
5. 在 `docs/architecture/modules/<module>.md` 写清 `Ownership`、`Module architecture`（多模块共载体必写 `owned` 行）与 4 列 `## Seams`（写作细则见 [architecture-method.md](references/architecture-method.md#模块页与-4-列-seams-写作规范)）；新增或修订 seam 读取[接线声明](../truth-mode/references/seam-wiring.md)。

## Carrier 聚合判据与边界

- 多个 Context/Capability 进入同一 carrier 仅两类合法依据：**共享必须原子提交的 canonical state 或同一不变量**，或**隐藏同一设计决策**；同进程、同部署单元、同库前缀或时序相邻均不构成聚合依据。
- 一个 carrier 至多 1 个 Context、至多 1 个 Capability（拆分中既有 carrier 可临时标 `pending-split`，拆完删除）；组合根 Context 为 `-`；ACL 只登记 Capability，外部 Context 不拥有 L2 AC；投影/缓存/纯转发不单独成为 carrier。
- 领域 owner 目录不得重叠或父子嵌套；存量代码暂在别处时 `owned` 按实际子目录声明，代码迁移归实施 Unit，不在设计 MR 改代码。
- Adapter 只调用 owner 并翻译结果，不重做高层业务判断；从业务触发到终态 readback 的链路由 L4 `sequenceDiagram` 与 `E2E` 验收（见 [`to-contract` 三节契约结构](../to-contract/SKILL.md#三节极简契约结构contract-shape)）。

## Upward closure and validation

- Domain 本地业务规则直接回链 L2 `US-NNNN/AC-XX`；语义自检按 [architecture-method.md](references/architecture-method.md#模块设计质量检查清单) 核对唯一 owner、深模块、跨 Context 一致性与聚合规则（跨层独立设计评审统一在 L4 `to-contract` 收口时执行一次）。
- 单级向上移交：发现上游业务规则或决策点缺陷时仅切换 [`to-story`](../to-story/SKILL.md) 修复验收后再返回。交付修订时按 [`ship-workflow` SSOT MR](../ship-workflow/references/submit.md#ssot-mr改动-l1l4-设计文档) 产出变更图。
- 验证命令（轻量合层档无 `ownership.md`/`modules/` 时直接跑 `<ssotctl> verify contract`）：
  - `<ssotctl> verify architecture`（与 `verify domain` / `make domain-check` 等价）
  - `<ssotctl> verify architecture --trace <US-NNNN/AC-XX>` / `--production-ownership`
  - 消费仓文档治理门禁（见[变更验证](../implement/references/validation.md#gate-命令清单)，未接入时报 `NOT_RUN`）

## Templates

- [Module architecture](templates/module/template.md)（独立 L3 核心模板） · [Domain](templates/domain/template.md)（按需） · [稳定 ID 契约](../truth-mode/references/stable-id-contract.md)
