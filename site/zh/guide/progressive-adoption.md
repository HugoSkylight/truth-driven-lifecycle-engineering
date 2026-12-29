---
title: 四档渐进接入与四层 SSOT 事实治理
description: 详解 TDLE 如何支持存量老仓从档 A（零文档）与档 B（Contract-First）起步，按复杂度平滑演进至完整 L1-L4 SSOT 治理，并坚持零反向依赖原则。
---

# 四档渐进接入与四层 SSOT 事实治理

**TDLE 绝不要求存量老项目停产补历史文档债。** 它提供四档渐进接入路径（`档 A` 到 `档 D`），仪式感严格随系统复杂度按需增长。`ssot-lint contract` 会根据仓库目录结构自动识别档位，无需维护模式开关。

## 我的项目应该从哪一档起步？

| 档位 | 适用场景 | 仓库最少真源物 | 启用的核心链路 |
| :--- | :--- | :--- | :--- |
| **档 A · 零文档通用工程档** | 存量旧仓首日排障、小修、独立脚本 | **零新增文档** | `clarity` · `engineering-playbooks` · `engineering-principles` · `unslop` · `code-review` · `ship-workflow` · `retro` |
| **档 B · 契约先行切片档（Contract-First）** | 小服务/CLI 新项目，或存量老仓绞杀收编单个高危模块 | **仅 1 份契约**（`docs/contracts/<slug>-contract.md`）+ 测试 `@covers(...)` | `to-contract`（无需先建 `L1–L3`）→ `implement` → 原生 CI（按需选配 `ssot-lint contract` / `readiness`） |
| **档 C · 业务故事 + 轻量契约档** | 业务规则多、但模块边界直观的单体或中型项目 | `docs/user-story/` + `docs/contracts/` | `to-story` → `to-contract`（`L3/L4` 合层）→ `implement` |
| **档 D · 全量四层企业 SSOT 档** | 多运行载体、强并发状态机、多人长期演进系统 | `MISSION.md` + `user-story/` + `architecture/` + `contracts/` | `to-outcome` → `to-story` → `to-architecture` → `to-contract`（按需 Quint/Lean）→ `to-plan` → `implement` → `ux-acceptance` → `retro` |

## 四层 SSOT 如何根治规范漂移？

在完整 `档 D` 治理下，每条工程事实只归属唯一上游 owner，下游不得私自补写或篡改上游语义：

1. **L1 Mission（`docs/MISSION.md`）**：系统使命、非目标与战略边界。
2. **L2 Outcome / Journey / Story / UX（`docs/outcome/`、`docs/user-journey/`、`docs/user-story/`、`docs/design/`）**：可量化业务结果、`UJ-NN.DXX` 决策分叉、SPIDR `Path`/`Rule` 用户故事（含二元 EARS `AC-XX` 与 `EX-XX` 实例），以及面向界面产品与 `UJ`/`US` 并行收敛并双向交叉验证（`UI/UX == US/UJ`）的 UX 定稿原型（`docs/design/UX-NN`，支持静态 HTML 与视觉设计图双形态，并与 UX 驱动的 `docs/design/DESIGN.md` 双向收敛）。
3. **L3 深模块架构（`docs/architecture/`）**：模块所有权（`ownership.md`）、4 列双向闭合 `## Seams`、跨载体 `system-overview.md` 及按需 DDD `docs/domain/`。
4. **L4 薄黑盒设计契约（`docs/contracts/`）**：公共接缝、不变量、Mermaid 类图/状态机/时序图，以及由真实测试用 `@covers(...)` 认领的 `FT`/`PBT` 验证账本。

当 Agent 在实施阶段发现直接上游缺失或冲突时，停止当前层并**单级向上移交**给直接上游 owner 修正，绝不在代码里原地妥协或打补丁。

## 零反向依赖在工程上意味着什么？

- 业务仓库 **CI 无需安装 TDLE 插件**；
- `AGENTS.md` **绝不硬编码 TDLE 插件名或内部技能名**；
- 无需维护私有 `docs/.ssot.json`（`.ssot-lint.json` 仅在自定义目录映射时可选）；
- 随时卸载 TDLE，业务仓库依然 100% 独立构建、测试与发布。
