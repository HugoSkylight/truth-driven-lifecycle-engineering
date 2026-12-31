---
name: truth-mode
description: >
  TDLE 唯一工作模式与路由入口。判断任务处在哪个环节、事实归 L1-L4 哪层 owner、只读读懂 Issue/PR/MR，
  并单跳路由至专项 playbook、协作 workflow、工程原则与按需多 Harness/ACP 循证派发。
  单文件确定性小改与普通问答不路由，直接做。
---

# Truth Mode

TDLE 统一入口。先读最近的 `AGENTS.md`，用户指令优先。事实归 L1–L4 owner，门禁与验证归 [`implement`](../implement/SKILL.md)，提交与硬确认门归 [`ship-workflow`](../ship-workflow/SKILL.md)。反引号原则名对应 [`../engineering-principles/principles/<slug>.md`](../engineering-principles/SKILL.md)（仅遇真实两难时按需深读 0–2 篇，严禁批量扫读）。

## 1. 当前环节与事实归属

先读当前事实（`git status` / `git diff`、当前分支与 PR/MR 状态、近端 `AGENTS.md` 与 `docs/README.md`），不凭记忆或上次摘要判断环节：

| 环节 | 判据 | 承接 |
| :--- | :--- | :--- |
| 首次接入 | 空白新仓或无 `docs/` 旧仓首次使用 TDLE，不知从哪档起步 | [全场景渐进接入指南](references/adoption.md)（按新/旧 × 简/繁选档 A/B/C/D，不强迫补齐历史债） |
| 前置澄清 | 想法模糊、未定名、可能对应多种问题形态或缺少客观验收 | [`clarity`](../clarity/SKILL.md)（产物为 `candidate`，不写 SSOT） |
| L1–L4 设计 | 事实归属不清，或某层 owner 缺失/需改（已获 Human 接受） | L1/L2 上半层 [`to-outcome`](../to-outcome/SKILL.md) · L2 Story [`to-story`](../to-story/SKILL.md) · L2 UX 原型与 UI 契约 [`to-design`](../to-design/SKILL.md)（与 UJ/US 并行收敛、分槽落盘） · L3 架构 [`to-architecture`](../to-architecture/SKILL.md)（简单项目可由用户选轻档合入 L4） · L4 契约 [`to-contract`](../to-contract/SKILL.md) |
| 计划 | 设计已接受但需多 Unit 拆分、前置底座或写面互斥的 Delivery DAG | [`to-plan`](../to-plan/SKILL.md)（单 Unit 免 Plan 直入 `implement`） |
| 实施与验真 | 任务/Plan、Contract 与写面就绪并获授权 | [`implement`](../implement/SKILL.md) → 独立评审 [`code-review`](../code-review/SKILL.md)（非平凡/核心 Direct MR 首次 push/开 MR 前默认必经，除非外层编排已强制绑定 `HEAD` 的独立评审） · 按需反 Slop [`unslop`](../unslop/SKILL.md) |
| 交付与验收 | 需写远端 PR/MR/工单、看护合入、真机体验验收或环境复盘 | [`ship-workflow`](../ship-workflow/SKILL.md) · [`ux-acceptance`](../ux-acceptance/SKILL.md) · [`retro`](../retro/SKILL.md) |

**核心红线（Stop and escalate）**：
- **仓库零反向依赖**：TDLE 是开发者/Agent 侧的可选方法论插件，绝不要求业务仓在 `AGENTS.md`/项目 skill 中硬编码 TDLE 插件名或内部 skill 名、绝不要求维护私有 `docs/.ssot.json`、绝不要求业务仓 CI 强绑本插件二进制；CI 护栏统一按 [分层 CI 护栏配方](../implement/references/ci-guardrails.md) 固化为标准工具或独立中立 Linter。
- 事实依赖由下游指向上游：L4 Contract / `@covers(...)` 测试 → L3 `ownership.md` / `## Seams` / Domain → L2 `US/AC/EX` → L2 `UJ/OC` → L1 `MISSION.md`；L2 UX 定稿原型 `UX-NN` → `UJ/US`（`DESIGN.md` 源于 UX 语境）。源码、原生 schema/DDL、测试与 CI 是实现事实，不是第五层 SSOT；与 Contract 不一致先判 drift。
- 下游不得补写上游语义。发现直接上游缺失或冲突时停止当前层，单级向上移交给直接上游 owner 修正，不跨层篡改。历史留 Git/Issue/MR，仓库零过程手稿。

## 2. 专项剧本与多模型 Workflows（单跳按需读取）

常规设计、实施与交付直接走上表 owner；遇到专项场景按需单跳读取：

- **13 套专项执行剧本**：排障/性能、原型/像素对齐、MR 看护/会话续接、跨 MR 链路体检（[chain-audit](../engineering-playbooks/playbooks/chain-audit.md)）与 Skill 盲测，见 [`engineering-playbooks`](../engineering-playbooks/SKILL.md)（非 SSOT 仓库也可直接触发）。
- **8 张多模型与专项卡片**：[council](workflows/council.md)（独立会审裁决） · [interrogate](workflows/interrogate.md)（多模型对抗挑刺） · [arena](workflows/arena.md)（同题多候选竞标） · [swarm](workflows/swarm.md)（并发分片覆盖） · [benchmark-checklist](workflows/benchmark-checklist.md)（性能数字核验） · [no-comments](workflows/no-comments.md)（评审前清注释） · [show-me-your-work](workflows/show-me-your-work.md)（仓外 `/tmp` 决策轨迹） · [bugbot-triage](workflows/bugbot-triage.md)（审查机器人分诊）

## 3. 工程判断原则与多 Harness 协作

- **建模与构造**：`model-the-domain`、`foundational-thinking`、`pull-complexity-down`、`type-system-discipline`、`boundary-discipline`、`redesign-from-first-principles`、`exhaust-the-design-space`、`experience-first`、`make-operations-idempotent`、`separate-before-serializing-shared-state`、`build-the-lever`。
- **安全、演进与发布**：`fail-closed-by-default`、`bound-every-resource`、`expand-and-contract`、`make-failures-diagnosable`、`design-for-rollback`。
- **做减法与验真**：`laziness-protocol`、`subtract-before-you-add`、`migrate-callers-then-delete-legacy-apis`、`minimize-reader-load`、`prove-it-works`、`test-behavior-not-implementation`、`make-tests-deterministic`、`fix-root-causes`、`attack-the-premise`、`explain-the-number`、`sequence-verifiable-units`。
- **执行纪律**：`outcome-oriented-execution`、`guard-the-context-window`、`never-block-on-the-human`、`encode-lessons-in-structure`。文本与文档统一遵守 [`unslop (writing)`](../unslop/references/writing.md)。
- **多 Harness / 模型派发**：默认零前置配置留在当前宿主；遇到需独立异族评审、高难推理或多模态走查，或需管理 `ssot-models.md` / `session hook` 时，读 [dispatch.md](references/dispatch.md) 与 [capabilities.md](references/capabilities.md)；委派子代理时把 [worker.md](worker.md) 全文贴在 brief 开头。

## 4. 共享参考（按需读取）

- [adoption.md](references/adoption.md)（新/旧 × 简/繁渐进接入） · [project.md](references/project.md)（消费仓绑定） · [design-method.md](references/design-method.md)（共享设计方法） · [impact-audit.md](references/impact-audit.md)（跨层影响核查） · [seam-wiring.md](references/seam-wiring.md)（接缝接线声明） · [stable-id-contract.md](references/stable-id-contract.md)（稳定 ID 契约） · [governance-whitepaper.md](references/governance-whitepaper.md)（完整治理模型） · [Mission 模板](templates/mission/template.md)
