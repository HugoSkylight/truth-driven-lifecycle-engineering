---
title: 16 个生命周期技能与 CLI 参考（ssotctl & ssot-lint）
description: TDLE 16 个闭集研发治理技能矩阵、纯 Go 本地运行时 ssotctl 与独立中立契约检查器 ssot-lint 完整命令参考。
---

# 16 个生命周期技能与 CLI 参考

TDLE 提供**16 个闭集技能**与两个职责清晰的 Go 单二进制工具：`ssotctl`（本地开发者/Agent 协同运行时）与 `ssot-lint`（可选独立中立 CI 契约检查器）。

## 16 个闭集技能矩阵

| 阶段 | 技能 | 核心职责 |
| :--- | :--- | :--- |
| **路由与模式** | `truth-mode` | 唯一入口路由：SSOT 层级归属判定、四档渐进接入、8 张多模型工作流卡（`council`、`interrogate`、`arena`、`swarm`）与 ACP 派发 |
| **前置澄清** | `clarity` | 用领域术语定型模糊需求、质疑隐含前提、拆解决策树并确立外部验收标准 |
| **设计与计划** | `to-outcome` | `L1` Mission 与 `L2` Outcome / User Journey（含 `UJ-NN.DXX` 决策分叉图） |
| | `to-story` | `L2` SPIDR `Path`/`Rule` 用户故事与二元 EARS `AC-XX` / `EX-XX` 实例表 |
| | `to-architecture` | `L3` 深模块归属（`ownership.md`）、4 列双向闭合 `## Seams`、`system-overview.md` 与按需 DDD `docs/domain/` |
| | `to-contract` | `L4` 薄黑盒设计契约（类图/状态机/时序 + `FT/PBT` 账本 + 按需 Quint/Lean）；支持独立 Contract-First 模式 |
| | `to-plan` | Delivery Plan DAG 与写面互斥原子 Unit 拆分 |
| | `to-design` | `L2` UX 定稿原型（`docs/design/UX-NN`，静态 HTML + 视觉设计图双形态，与 `UJ/US` 并行收敛并双向交叉验证）与 UX 驱动的 `docs/design/DESIGN.md` 7 键视觉契约、原生 token 单测 / `stylelint` 与真机几何验收 |
| **实施、评审与演进** | `implement` | Red-first Unit 实施、就绪度预检、风险触发变异测试与 Static / Behavior / Live 三层 Proof |
| | `engineering-principles` | 31 条单跳按需读取的工程判断原则（仅在真实两难时深读 0–2 篇，严禁批量加载） |
| | `engineering-playbooks` | 12 套专项执行剧本（`bug-fix`、`perf-issue`、`hillclimb`、`runtime-forensics`、`prototype`、`babysit`、`eval`） |
| | `unslop` | 反 Slop 单跳入口：`writing`（去 AI 腔）、`code`（增量简化与反补丁债）、`design`（反模板味） |
| | `code-review` | 单轮独立高阶评审，配备 `L1–L5` 安全置信梯 |
| | `ship-workflow` | 双轴代码托管（GitHub / GitLab）× 任务系统（Issues / Linear / Jira / Notion / 飞书）交付工作流与硬确认门 |
| | `ux-acceptance` | 部署后 5–10 个隔离 Persona 真机浏览器走查与自包含 HTML 可视化对比报告 |
| | `retro` | 跨宿主会话复盘与周期性 Dreaming 规则修剪（`PRUNE / MERGE / PROMOTE / TUNE`），强制留出集验证 |

## 本地 Agent 运行时：`ssotctl`

```text
ssotctl init [--scope project|user] [--force] [--bin-dir <dir>] [--no-bin]
ssotctl peer discover | probe | register | trust | run
ssotctl retro sessions [--days 7] [--all-repos] [--harness claude,codex,omp,antigravity] [--extra-dir label=dir]
ssotctl setup check
ssotctl setup configure-models --document <file>
ssotctl version
```

所有命令均支持 `--repo <dir>` 与 `--json`。

## 独立中立契约检查器：`ssot-lint`

`ssot-lint` 零依赖 TDLE 或任何 Agent 插件。Go 测试扫描使用内置 `go/ast`；TypeScript / JavaScript / Python / Rust 扫描使用 `@ast-grep/cli`。

```text
ssot-lint contract [paths... | --all | --against <base>]
ssot-lint readiness [--check <ID> ...] [--verify-implementation] <contract paths...>
ssot-lint ownership [--against <base>] [--production-ownership]
ssot-lint ac-titles [--against <base>] [--fix]
ssot-lint scan weak-tests
ssot-lint version
```
