---
name: code-review
description: >
  三阶段漏斗评审：ssot-lint（0-token）→ alint --dirty（低成本文档/Slop 预筛）→ 异族强模型盲审（含有界增量复审）。
  固定 base...HEAD；只报告不修复。test-diff 审计与改测试反问生产前提置顶；@covers 降为纯索引指针。
---

# Code Review

对调用方给定固定点到 `HEAD` 的 diff 做独立高阶评审。只产出结论：不改文件、不提交、不开 MR。原则与 playbooks 为 opt-in。

## 0. 三阶段漏斗（必须按序）

1. **`ssot-lint`（0-token 确定性）**：跑已接入机械门禁；已覆盖项不复读。未接入报 `NOT_RUN`。
2. **`alint --dirty`（低成本/本地模型）**：有 `alint.config.*` / `.alint/config.toml` 时运行（真实旗标；无 git 改传路径）。只认退出码。未配置 `SKIPPED`；CLI 缺失 `UNAVAILABLE`。
3. **异族强模型盲审**：剥离作者自辩；只给 `base...HEAD`、Spec、近端 `AGENTS.md`。**置顶 test-diff 审计与改测试反问生产前提**。

任一阶段 `Fail`/`blocker` 未清零，不得 merge-ready。

## 1. 固定点

```sh
git rev-parse --verify <fixed-point>^{commit}
git diff <fixed-point>...HEAD
git log <fixed-point>..HEAD --oneline
```

引用不可解析或 diff 为空时停止。

## 2. Spec、独立性与 `@covers`

- Spec：Issue/MR/Plan → 调用方路径 → L4 Contract + L2 `US/AC/EX`。皆无则 `no spec available`。
- **`@covers(...)` 纯索引指针**，不构成反作弊。反作弊：异族盲审 + PBT + 变异测试 + 真实执行证据（show the tape）。
- 异族评审；`inline fallback`、作者同模型自审或同厂商同模型族互审（含同代变体及高/同/低推理档位）一律标 `NON_INDEPENDENT_REVIEW`，不得冒充独立评审。未预授权外送 → `REVIEW_EGRESS_UNAUTHORIZED` fail-closed。
- 头信息必含：作者模型 ID、评审模型 ID、评审模型提供方/族。

## 3. 盲审焦点、有界增量复审与红线

1. **改测试反问生产前提（红线）**：改既有测试时钟/顺序/重试/超时/跳过或删断言，须证生产路径同等条件下不失效；缺证明 → `blocker`。
2. **高风险对抗破坏探针（Adversarial Probe Gate）**：触及并发/锁/缓存/重试/连接池/调度/超时/批量写/迁移时，异族评审须实跑 1–2 项坏边界（含生产贴顶、嵌套重试风暴、底层库默认如 `keepalive_expiry`、最大批次 `EXPLAIN (ANALYZE, BUFFERS)`、不 mock 紧邻层串联）。
3. 契约/业务缺口、真实运行缺陷、测试反假绿、精简度、契约防线防弱化。
4. **退役/根治双证**：全仓静态 + **同机制模式横扫** + 工单 open issues；加运行态遥测。无权限标 `LIVE_UNVERIFIED`。
5. 5 级安全置信梯：核心安全事实停在 `L1–L2` 时结论 `unproven` 并阻断合入就绪。
6. **生产可达性门槛（反合成复现陷阱）**：`blocker`/`should` 须指明真实生产入口可达路径；合成反例降为 `nit`/`dismissed`。
7. **有界增量复审**：首轮有已确认 `blocker` 或修复触及安全/并发/迁移时，必须对 **修复增量 diff + 受影响不变量** 再审 1 次；禁借复审扩 `nit`。

分级：`blocker | should | nit`。`nit` 默认 `dismissed`。分歧可升级 council（opt-in）。

## 4. 汇总与 Decision Card

评论必含：`base...HEAD` SHA（或目录哈希）、作者/评审模型与族、三阶段结果、证据级、未跑项。允许 `/tmp` 只读复现脚本（用完即删）。

合入/高风险动作用 [Decision Card](../../docs/tdle-2.0/decision-card.md) 绑定 Target + Snapshot Fingerprint；批准后改动即失效。

无 `blocker`/`should`/`unproven` → `clean`（≤15 行）。
