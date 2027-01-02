---
name: engineering-playbooks
description: >
  Opt-in 归档：专项工程执行剧本库。默认热路径不触发。仅当用户点名或显式要求专项剧本时使用。
  按需单跳路由到 13 套独立操作剧本：排障与性能（bug-fix、perf-issue、hillclimb、runtime-forensics、trace-forensics）、
  原型与像素对齐（prototype、visual-parity）、看护与会话连续性（babysit、session-pickup、pause-safely）、
  跨 MR 链路体检（chain-audit）、Skill 编写与盲测（authoring-a-skill、eval）。常规 L1-L4 设计、实施与交付走 truth-mode / to-* / implement / ship-workflow，不进本 skill。
---

# Engineering Playbooks

**归档 / opt-in。** 默认会话路由不加载本 skill。重新纳入热路径或把散文步骤晋升进 `alint` 前，先读 [ARCHIVE.md](ARCHIVE.md) 的 A/B Holdout 协议与 `>= 2` 次真实交付复发门槛。

专项任务操作剧本单跳索引。一次只按当前任务读取**命中的 1 份剧本**，步骤原样抄入清单，跳过项写 `skip: <reason>`，不一次全读。

| 分类 | 剧本 | 何时读取 |
| :--- | :--- | :--- |
| **排障与性能** | [bug-fix](playbooks/bug-fix.md) | 复现缺陷、二分定位根因、补回归测试并收口 |
| | [perf-issue](playbooks/perf-issue.md) | 接口或页面变慢，采基线 trace、按七诀优化并复测 |
| | [hillclimb](playbooks/hillclimb.md) | 围绕单一量化指标逐轮做实验、保真对比与回退 |
| | [runtime-forensics](playbooks/runtime-forensics.md) | 内存泄漏、空转占核等运行时症状的现场插桩诊断 |
| | [trace-forensics](playbooks/trace-forensics.md) | 分析已采集的 `cpuprofile`、`trace`、`spindump` 或堆快照 |
| **原型与视觉** | [prototype](playbooks/prototype.md) | 在仓库外用最轻草稿快速裁决设计或行为分叉 |
| | [visual-parity](playbooks/visual-parity.md) | 两套 UI 实现的像素级图像 diff 等价对齐 |
| **看护与续接** | [babysit](playbooks/babysit.md) | 值守 PR/MR 冲突、评论线程与 CI 直到 merge-ready |
| | [chain-audit](playbooks/chain-audit.md) | 跨 MR 链路横向体检、并行分支拓扑收口、Swarm 集成与长会话治理 |
| | [session-pickup](playbooks/session-pickup.md) | 接手或恢复前序 Agent 的在途工作 |
| | [pause-safely](playbooks/pause-safely.md) | 暂停前安全挂起工作树与状态，确保可无损续接 |
| **Skill 演进** | [authoring-a-skill](playbooks/authoring-a-skill.md) | 编写或精简 `SKILL.md`，只留改变决策的文字 |
| | [eval](playbooks/eval.md) | 盲测 Skill 或提示词改动的真实行为收益 |

## 边界

- 剧本决定专项任务的取证与推进步骤；事实归属、验证红线与交付授权仍由 [`truth-mode`](../truth-mode/SKILL.md)、[`implement`](../implement/SKILL.md) 与 [`ship-workflow`](../ship-workflow/SKILL.md) 拥有。
- 原则判断按需查 [`engineering-principles`](../engineering-principles/SKILL.md)；反 Slop 清理按需查 [`unslop`](../unslop/SKILL.md)。
