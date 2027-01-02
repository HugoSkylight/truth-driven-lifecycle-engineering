---
name: to-outcome
description: 产出 L1 Mission、L2 Outcome 与 User Journey（含决策点 `UJ-NN.DXX`）。新增或修改使命、业务结果、指标口径、旅程步骤或决策分叉时触发；不用于 User Story 与 L3/L4。
---

# To Outcome

进入设计读[共享设计方法](../truth-mode/references/design-method.md)；修订本层 SSOT 执行[跨层影响核查](../truth-mode/references/impact-audit.md)。

## 输入与顺序

1. 读 `docs/MISSION.md`；仅使命、战略周期或使命级负边界变化时改它。
2. 一个主要受益者的一种可观察状态变化 → Outcome：`docs/outcome/OC-NNNN-<slug>.md`。
3. 一个角色、一个情境、一个端到端目标 → Journey：`docs/user-journey/NN-<slug>.md`。
4. 口径/窗口/阈值/护栏/终点/决策点边界有多种合理解释时，先列候选场景、取舍与影响，用户确认后再写入 owner。
5. 需要业务规则或交付切片时停本 skill，进入 [`to-story`](../to-story/SKILL.md)。

场景检视只服务本层价值与可观察终态。禁止产出 `AC-*`、`EX-*` 或技术方案。

## 输出边界

- Mission：为何存在、长期价值、使命级护栏；不引用任何下游 ID。
- Outcome：统计总体、成功定义、公式、门槛、窗口、护栏；不含功能或技术方案。仅一个主要受益者、一个可计算状态变化。成功/失败/排除/缺失数据口径须可一致解释；无依据不编造阈值和样本。
- Journey 固定四节：`## 1. 基本信息`、`## 2. 旅程边界`、`## 3. 业务流程图与决策点`、`## 4. Outcome 对齐`。
  - 第 3 节：Mermaid `flowchart TD` 标定 `UJ-NN.SXX` 与 `UJ-NN.DXX`；三列节点表 `| 节点 | 类型 | 说明 |`。转移、分支与终点只由流程图出边承载，不设「结局」列。`UJ-NN.DXX` 至少两条出边。节点用用户活动与业务决策命名。
  - 第 4 节：`| Outcome | 受影响节点 | 可观察的用户行为信号 |`，节点对齐 `OC-NNNN`。
- Journey 严禁反向引用 `US-NNNN` 或 `UX-NN`（单向依赖防环）。下游只引用上游；本层不维护消费者清单。
- 面向界面的产品可与 `to-story` / `to-design` 并行探索，定稿后分槽落盘。仓库维护 `docs/design/` 时，L2 验收由 `to-design` 做 `UI/UX ↔ US/UJ` 双向交叉验证。
- 候选假设、计划、进度和运行结果留在 Issue/MR。

## 闭环与移交

1. owner-local 验收：确认语义、边界与可观察终态。跨层独立设计评审统一在 L4 `to-contract` 收口时执行一次。
2. candidate 下游同步：只把已接受的稳定 ID、边界与结果口径交给 `to-story`。下游未同步不阻断本层接受。
3. 本层缺陷只在本层修复后逐层返回；严禁下游原地妥协。直接上游是用户/使命责任人。

Journey 须用角色正常与适用中断场景到达真实终点，并知道由谁做什么下一步。分歧回当前语义 owner。示例、原型和 AC 通过不证明 Outcome 已达标。

机械核对交给 `alint` + `ctl gate` / `ssot-lint`（未接入报 `NOT_RUN`）。本层设计修订不跑行为/现场/变异测试。交付修订按 [`ship-workflow` SSOT MR](../ship-workflow/references/submit.md#ssot-mr改动-l1l4-设计文档) 产出变更图。向下交接 [`to-story`](../to-story/SKILL.md)。

## Templates

- [Mission](../truth-mode/templates/mission/template.md) · [Outcome](templates/outcome/template.md) · [User Journey](templates/user-journey/template.md) · [稳定 ID 契约](../truth-mode/references/stable-id-contract.md)
