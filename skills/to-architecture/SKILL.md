---
name: to-architecture
description: 把 L2 User Story 产出为 L3 深模块架构（`ownership.md`、`modules/` 4 列 `## Seams`、`system-overview.md`）与按需领域模型（`docs/domain/`）。修改模块职责、接缝、不变量或载体归属时触发；用户可选跳过并直入 `to-contract`。
---

# To Architecture

进入设计读[共享设计方法](../truth-mode/references/design-method.md)与[跨层影响核查](../truth-mode/references/impact-audit.md)。实质取舍读 [architecture-method.md](references/architecture-method.md)。

核心：**Parnas 信息隐藏、Ousterhout 深模块、显式 Seams**。DDD（`docs/domain/*.md`、Bounded Context、ACL）可选。是否独立 L3 由用户决定：轻量合层档跳过 `ownership.md`/`modules/` 直入 [`to-contract`](../to-contract/SKILL.md)（保留 `FT/PBT` 与 `@covers(...)`）；独立 L3 产出 `docs/architecture/ownership.md`、`modules/<module>.md`（4 列 `## Seams`）、按需 `system-overview.md`；多上下文冲突增补 `docs/domain/<domain>.md`。

## Entry gate

只接收 L2 `US-NNNN/AC-XX` 已 `accepted` 的语义。旧仓收编见 [adoption.md](../truth-mode/references/adoption.md)。会改 L2 则返回 [`to-story`](../to-story/SKILL.md)，L3 不得自创。

## 产出顺序

1. 读 `US-NNNN/AC-XX` 与适用 `EX-XX`；轻量档直转 `to-contract`。
2. 按需 `docs/domain/<domain>.md`：context、owner、外部 canonical 边界、`## 不变量`（非空，`- `INV-NN`：<单条规则>`；不落表名/字段/库拓扑）。
3. `docs/architecture/system-overview.md`：按需 `## 架构能力闭集`；成对 `## 生产执行拓扑闭集` / `ownership.md` `## 生产组合根闭集`（`pure`/`process-module`；`pure` 的 Context 为 `-`）。
4. `docs/architecture/ownership.md`：carrier、`Backing Components`（无存储写 `none`）、`External Providers`（`external:<name>` 或 `none`）。L3 不产表清单、字段或宏观 ER。
5. `docs/architecture/modules/<module>.md`：`Ownership`、`Module architecture`（多模块共载体必写 `owned`）、4 列 `## Seams`（[architecture-method.md](references/architecture-method.md#模块页与-4-列-seams-写作规范)）。seam 读 [seam-wiring.md](../truth-mode/references/seam-wiring.md)。

## Carrier 聚合判据与边界

- 同 carrier 仅两类合法依据：**共享必须原子提交的 canonical state 或同一不变量**，或**隐藏同一设计决策**。同进程、同部署、同库前缀或时序相邻不构成聚合依据。
- 一 carrier 至多 1 Context、至多 1 Capability（拆分中可暂标 `pending-split`）。组合根 Context 为 `-`。ACL 只登记 Capability；外部 Context 不拥有 L2 AC。投影/缓存/纯转发不单独成 carrier。
- owner 目录不得重叠或父子嵌套。存量代码暂在别处时 `owned` 按实际子目录声明；迁移归实施 Unit，设计 MR 不改代码。
- Adapter 只调用 owner 并翻译结果。终态 readback 由 L4 `sequenceDiagram` 与 `E2E` 验收（见 [`to-contract` 三节契约结构](../to-contract/SKILL.md#三节极简契约结构contract-shape)）。

## Upward closure

Domain 规则回链 L2 `US-NNNN/AC-XX`。跨层独立设计评审统一在 L4 收口。上游缺陷单级切换 [`to-story`](../to-story/SKILL.md)。交付修订按 [`ship-workflow` SSOT MR](../ship-workflow/references/submit.md#ssot-mr改动-l1l4-设计文档) 产出变更图。机械核对交给 `alint` + `ctl gate` / `ssot-lint`（`make domain-check`；Tier 3：`ssot-lint ownership`）。未接入报 `NOT_RUN`。

## Templates

- [Module](templates/module/template.md) · [Domain](templates/domain/template.md) · [稳定 ID 契约](../truth-mode/references/stable-id-contract.md)
