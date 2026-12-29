---
name: to-outcome
description: 产出 L1 Mission、L2 Outcome 与 User Journey（含决策点 `UJ-NN.DXX`）。新增或修改使命、业务结果、指标口径、旅程步骤或决策分叉时触发；不用于 User Story 与 L3/L4。
---

# To Outcome

进入设计时使用[共享设计方法](../truth-mode/references/design-method.md)，从项目绑定找到当前事实和责任人。

新增或修订本层 SSOT 时必须执行[跨层影响核查](../truth-mode/references/impact-audit.md)：修改前后图共同决定阅读范围，
相关层级全部核查，写权限与缺陷移交仍按本 skill 执行。

## 输入与顺序

1. 读取 `docs/MISSION.md`；只有使命、战略周期或使命级负边界真的变化时才修改它。
2. 将一个主要受益者的一种可观察状态变化落成 Outcome。
3. 将一个角色在明确情境中的端到端目标落成 User Journey，内嵌业务流程图（Mermaid `flowchart TD`，标定步骤节点 `UJ-NN.SXX` 与决策分叉点 `UJ-NN.DXX`），并在 `## 4. Outcome 对齐` 表将每个节点对齐 `OC-NNNN`。
4. 当总体口径、观察窗口、阈值、不可牺牲指标、旅程终点或决策点边界存在多种合理解释时，先向用户列出候选
   场景、取舍与影响，获得确认后再写入当前 owner。
5. 若后续业务规则或交付切片需要设计，停止本 skill 并进入 [`to-story`](../to-story/SKILL.md)。

场景检视只服务于本层价值和可观察终态。它可以用正常、失败和中断场景发现口径冲突，但不得产出
`AC-*`、`EX-*` 或任何技术方案；暴露决策点旁路规则或交付切片时交给 `to-story`，改变使命、结果口径
或旅程承诺时由本层责任人裁决。

## 输出边界

- Mission 拥有产品为何存在、长期价值和使命级护栏，不引用任何下游 ID。
- Outcome 拥有统计总体、成功定义、公式、门槛、窗口和护栏，不包含功能或技术方案。
- Journey 固定四节：`## 1. 基本信息`、`## 2. 旅程边界`、`## 3. 业务流程图与决策点`（Mermaid `flowchart TD` 标定 `UJ-NN.SXX` 与 `UJ-NN.DXX` + 三列节点表 `| 节点 | 类型 | 说明 |`）、`## 4. Outcome 对齐`（`| Outcome | 受影响节点 | 可观察的用户行为信号 |`）；节点职责写「说明」，步骤转移、决策分支与终点唯一由同节 `flowchart TD` 出边承载，不设「结局」列重复抄写；删除主观心理描写大表与重复总结，严禁反向引用下游 `US-NNNN` 或 `UX-NN`（单向依赖防环）。面向界面的产品可在定义期与 `to-story`（`US`）及 `to-design`（UX 原型）并行探索以暴露隐藏分支，定稿后分槽落盘；若仓库维护 `docs/design/`，L2 验收须由 `to-design` 完成 `UI/UX ↔ US/UJ` 双向交叉验证（`UJ` 本身仍不反向引用 `UX-NN`）。
- 候选假设、计划、进度和运行结果留在 Issue/MR，不进入这些文件。

## 三阶段闭环与缺陷移交

1. **上游语义裁决与 owner-local 验收**：先确认 Mission/Outcome/Journey 的当前语义、边界和可观察
   终态；本层机械断言与业务场景自检完成前，不向下游宣称接受（跨层独立设计评审统一在 L4 `to-contract` 收口时执行一次）。
2. **candidate 下游同步**：只把已接受的稳定 ID、边界与结果口径作为 candidate 交给 `to-story`；
   下游尚未同步或尚不存在，不阻断本层接受，也不在本层维护下游消费者清单。
3. **跨层结构门禁闭环**：下游形成后由各自 owner 校验反向引用与结构闭合。发现 Journey/Outcome
   直接缺陷时只切换本层修复并重跑本层验证，再逐层返回；严禁在下游原地妥协。

## Design completion

- 用本阶段真实的价值冲突检验 Mission 能否裁决取舍；技术方案变化不应自动改变使命。
- Outcome 的成功、失败、排除与缺失数据口径可一致解释；没有依据时不能编造阈值和样本。
- 用角色的正常与适用中断场景检验 Journey 是否到达真实终点，是否知道由谁做什么下一步。
- 分歧回当前语义 owner；示例、原型和 AC 通过不证明 Outcome 已达标。
- 交付本层修订时同时产出变更图并控制规模，规则见 [`ship-workflow` SSOT MR](../ship-workflow/references/submit.md#ssot-mr改动-l1l4-设计文档)。

## Validation

- 每个 Outcome 只有一个主要受益者和一个可计算状态变化。
- 每个 Journey 只有一个角色、情境、目标和视图；节点以用户活动与业务决策（`UJ-NN.SXX` / `UJ-NN.DXX`）而非技术组件命名，严禁引用 `US-NNNN`。
- 下游只引用上游，不把消费者清单写回 Mission、Outcome 或 Journey。
- 验证范围按[变更验证](../implement/references/validation.md)的任务类型与改动面选择。本层设计修订只要求 Mission/Outcome/Journey 结构、语义与受影响下游结构闭环；未改生产代码时不运行行为、现场或变异测试。
- 结构核对：优先运行仓库自有文档治理检查（未接入时报 `NOT_RUN`），并核对 Mission 不引用下游 ID、
  Outcome 必选章节与禁含下游消费者 ID、Journey 四节结构与三列节点表（拒绝带「结局」列的四列旧格式）、`UJ-NN.(D|S)\d{2}` 节点提取及 `OC-NNNN` 对齐、
  `UJ-NN.DXX` 决策点在流程图中至少包含两条出边分支、Journey 禁引 `US-NNNN` 单向防环、README 索引一致性。
  Mermaid 语法由仓库原生 Mermaid 检查器或评审负责，不强绑外部插件二进制。
- 语义自检：用业务场景检验 Mission 是否裁决价值冲突、Outcome 口径是否闭合、
  Journey 流程图主干与决策点是否到达可观察终态；脚本通过不构成这些结论。
- 缺陷移交与恢复：直接上游是用户/使命责任人；本层缺陷由本层修复，向下交接至
  [`to-story`](../to-story/SKILL.md)。

## Templates

- [Mission](../truth-mode/templates/mission/template.md)
- [Outcome](templates/outcome/template.md)
- [User Journey](templates/user-journey/template.md)
- 创建或改义 ID 时读取[稳定 ID 契约](../truth-mode/references/stable-id-contract.md)。
