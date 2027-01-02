---
name: truth-mode
description: >
  TDLE 默认静默入口。开工只遵守 MUST-DO / FORBID；小改走最轻档。仅在跨模块边界、不可逆操作、架构或契约变更、
  或命中 high_risk_paths 时升级到 L1–L4 核心 skill。playbooks 与 principles 为 opt-in 归档。
---

# Truth Mode

默认静默开工。先读最近的 `AGENTS.md`，用户指令优先。不预读 playbooks、principles、workflows 或 worker 全文。

## MUST-DO

- 用当前事实判断环节：`git status` / `git diff`（无 git 则看目录现状）、近端 `AGENTS.md`、已接受的 L1–L4 owner。不凭记忆或上次摘要。
- 1 分钟可撤销：改文件前确认能在约 1 分钟内回到改前状态。有 git 时优先本地提交或可丢弃的工作区；无 git 目录在大改前建议 `git init`（或先做目录快照），再动手。
- 事实归层：L4 Contract / 测试 → L3 `ownership.md` / `## Seams` → L2 `US/AC/EX` 与 `UJ/OC` → L1 `MISSION.md`。源码、schema、测试与 CI 是实现事实。下游不补写上游语义。
- 验证看真实产物：测试、命令退出码、运行输出。未跑标 `NOT_RUN`。
- 触及配置的 `high_risk_paths`（glob/前缀，见消费仓 `.ssot-lint.json`）必须升级，不得静默跳过。

## FORBID

- 把 [`engineering-playbooks`](../engineering-playbooks/SKILL.md) 或 [`engineering-principles`](../engineering-principles/SKILL.md) 推进默认热路径，或开工前批量扫读。
- 无升级触发时强行铺开完整 L1–L4 工作流。
- 下游改上游语义、改弱测试或契约凑绿、把未跑检查报成通过。
- 要求业务仓反向依赖本插件、私有 `docs/.ssot.json` 或把本插件二进制绑进消费仓 CI。
- 未授权的 commit / push / merge / 删除 / 指令文件修改。

## 自动分档

最轻档（不走重 L1–L4）：单文件确定性小改、普通问答、小脚本、一次性原型、无 git 目录里的局部编辑。直接做，并用本地命令或测试验真。

仅在以下触发时升级到完整 L1–L4：

1. 跨模块边界
2. 不可逆或破坏性操作
3. 架构或契约变更

`high_risk_paths` 命中视同强制升级。

## 核心路由

| 环节 | 承接 |
| :--- | :--- |
| 意图不清 | [`clarity`](../clarity/SKILL.md) |
| L1–L4 设计 | [`to-outcome`](../to-outcome/SKILL.md) · [`to-story`](../to-story/SKILL.md) · [`to-design`](../to-design/SKILL.md) · [`to-architecture`](../to-architecture/SKILL.md) · [`to-contract`](../to-contract/SKILL.md) |
| 多 Unit 计划 | [`to-plan`](../to-plan/SKILL.md)（单 Unit 免 Plan） |
| 实施与验真 | [`implement`](../implement/SKILL.md) → 独立评审 [`code-review`](../code-review/SKILL.md) · 按需 [`unslop`](../unslop/SKILL.md) |
| 交付与复盘 | [`ship-workflow`](../ship-workflow/SKILL.md) · [`ux-acceptance`](../ux-acceptance/SKILL.md) · [`retro`](../retro/SKILL.md) |

首次接入见 [adoption.md](references/adoption.md)。

## Opt-in 归档

- 专项剧本与原则：仅用户点名时打开 [`engineering-playbooks`](../engineering-playbooks/SKILL.md) / [`engineering-principles`](../engineering-principles/SKILL.md) 及其 [ARCHIVE.md](../engineering-playbooks/ARCHIVE.md)。跨 MR 链路体检剧本路径：`playbooks/chain-audit.md`。
- 原则叶子索引（禁止默认扫读）：`laziness-protocol`、`foundational-thinking`、`redesign-from-first-principles`、`attack-the-premise`、`subtract-before-you-add`、`minimize-reader-load`、`outcome-oriented-execution`、`experience-first`、`exhaust-the-design-space`、`build-the-lever`、`model-the-domain`、`boundary-discipline`、`type-system-discipline`、`make-operations-idempotent`、`migrate-callers-then-delete-legacy-apis`、`separate-before-serializing-shared-state`、`pull-complexity-down`、`fail-closed-by-default`、`bound-every-resource`、`expand-and-contract`、`prove-it-works`、`fix-root-causes`、`sequence-verifiable-units`、`test-behavior-not-implementation`、`make-tests-deterministic`、`explain-the-number`、`make-failures-diagnosable`、`design-for-rollback`、`guard-the-context-window`、`never-block-on-the-human`、`encode-lessons-in-structure`。
- 多模型卡片与工人说明仍可按需打开：[council](workflows/council.md) · [interrogate](workflows/interrogate.md) · [arena](workflows/arena.md) · [swarm](workflows/swarm.md) · [benchmark-checklist](workflows/benchmark-checklist.md) · [no-comments](workflows/no-comments.md) · [show-me-your-work](workflows/show-me-your-work.md) · [bugbot-triage](workflows/bugbot-triage.md) · [worker.md](worker.md) · [dispatch.md](references/dispatch.md) · [capabilities.md](references/capabilities.md)。
