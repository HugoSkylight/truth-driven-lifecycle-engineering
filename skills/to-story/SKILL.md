---
name: to-story
description: 按 SPIDR 把 Mission、Outcome 与 User Journey 切成 L2 User Story（`Path` 主干与 `Rule` 旁路，含 `AC` 与 `EX`）。新增或修改业务切片、决策点规则或验收标准时触发；不用于 L3/L4。
---

# To Story

进入设计读[共享设计方法](../truth-mode/references/design-method.md)；修订本层 SSOT 执行[跨层影响核查](../truth-mode/references/impact-audit.md)。

## 输入与顺序

1. 读 Mission、Outcome、Journey（`UJ-NN.SXX` / `UJ-NN.DXX`）。上游缺失或冲突时返回 [`to-outcome`](../to-outcome/SKILL.md)。
2. 按 **SPIDR** 从 `UJ-NN` 纵向切 `US-NNNN`（`docs/user-story/US-NNNN-<slug>.md`）：
   - **P — Path US**：每条 `UJ-NN` 先切 1 条从触发直达用户可见成功终态的主路径（锚 `UJ-NN`）。禁止按水平步骤 `S01..S07` 横切。
   - **R — Rule US**：`UJ-NN.DXX` 产生不同可见结局时，复杂场景拆独立 `Rule US`（锚一个或多个 `UJ-NN.DXX`；`EX` 的 `Given` 固定为 `[UJ-NN.DXX 状态] + Δ 条件`）。简单场景写成主干旁路 `AC`，行内标 `@UJ-NN.DXX`。
   - **D — Data**：同一路径、同一结局的参数枚举留在 `EX-XX`，不按笛卡尔积拆文件。
   - **I — Interfaces**：不同角色或独立生命周期归各自 `UJ`。
3. 旁路、正常拒绝或主路径有多种合理业务解释时，先列候选场景、取舍与影响，用户确认后再写入 owner。
4. L2 完整后进入 [`to-architecture`](../to-architecture/SKILL.md)；轻量合层档可直入 [`to-contract`](../to-contract/SKILL.md)。

## Ownership

- 固定三节：`## 1. C1 Card` 关联 `OC-NNNN`；`## 2. 旅程锚点与切分类型` 仅一条 `| 切分类型 | 锚点 |`（`Path`→`UJ-NN`，`Rule`→`UJ-NN.DXX`）；`## 3. C3 Confirmation` 承载 `AC-XX` 与按需 `EX-XX` `Given / When / Then`。拒绝四节旧结构与 `Must / Never` 护栏节。
- `AC-*` 是业务规则与切片验收的唯一 L2 输出锚点。`EX-*` 从属于某条 `AC-*`，不拥有独立业务事实。
- **平级不互指**：`US` 不引用其他 `US-NNNN` 或 `UX-NN`。下游唯一输出锚点为 `US-NNNN/AC-XX`（及 `US-NNNN/EX-XX`）。
- 可与 `to-design`（`docs/design/UX-NN`）并行迭代；仓库维护 `docs/design/` 时由 `to-design` 做 `UI/UX ↔ US/UJ` 双向交叉验证。`US` 只写业务 `AC/EX`，不写布局/视觉，不反向引用 `UX-NN`。
- AC 只描述业务可观察结果，不指定服务、接口、表、文件、测试或 gate。普通且唯一明确的 AC 不强制 `EX-*`；分支、组合、边界、失败、恢复、顺序/currentness 或高风险规则才需要。
- 向下只传稳定 ID。Story 不维护 `E2E-*`/`FT-*`/`PBT-*`、测试路径、执行结果或消费者清单。一个 Story 可被多个 L4 引用。不写计划、优先级、Issue/MR 状态或测试结果。

## AC 粒度（一条 AC = 一条 EARS 规则）

- 一组前置条件（可“或”并列、同一结局）+ 至多一个触发 + 一组同时成立的系统响应。Rule AC 前置条件必须引用其锚定的 `UJ-NN.DXX`。
- 第二条触发，或响应按条件分叉出不同结局时，拆成多条 AC。同时成立的多个响应要素保持一条 AC。只差参数的场景留在 `EX-*`。
- 一条规则只有一个 owner AC。多处成立的前提写进对应 `AC-XX` 前置条件，不另设护栏节。
- 每条 Rule AC 至少 1 条 `EX-*`；主路径不强制。`EX-*` 只说明一条 AC，不得夹带 AC 未定义的规则。
- 新 AC 用 `AC-NN` 递增；旧 ID 退役不复用；禁用 `AC-04a`。拆分/去重 MR 给出旧→新映射，不按分号或句长机械拆分。
- Journey 缺决策点时单级上交 [`to-outcome`](../to-outcome/SKILL.md)，不在 Story 自造分支。`UJ-NN.DXX` 已有对应分支时，细化前置/触发/响应属于 L2 本职；不新增或推翻 `UJ` 拓扑时，严禁向 `UJ`、`OC` 或 `MISSION.md` 倒灌括号补丁或实现恢复尾注。

## 闭环与移交

1. 先核对上游直接承诺，再完成 SPIDR 与 3C/INVEST。跨层独立设计评审统一在 L4 `to-contract` 收口。不为实现便利改上游。
2. 只把已接受的 `US-NNNN/AC-XX`（及 `EX-XX`）交给下游。下游未同步不阻断 L2 接受。
3. 每条 `UJ-NN` 至少 1 份 `Path US`；每个 `UJ-NN.DXX` 由 `Rule US` 或主干 `AC`（`@UJ-NN.DXX`）覆盖；Outcome/AC 闭合；平级 `US` 零互指。
4. 上游缺陷只切换 [`to-outcome`](../to-outcome/SKILL.md) 修复后再返回。未决问题留 Issue/MR。只有 owner 裁决可改 Story AC。相同条件须得到一致判定，并能指出 `US-NNNN/AC-XX`。

机械核对交给 `alint` + `ctl gate` / `ssot-lint`（未接入报 `NOT_RUN`）。本层设计修订不跑行为/现场/变异测试。交付修订按 [`ship-workflow` SSOT MR](../ship-workflow/references/submit.md#ssot-mr改动-l1l4-设计文档) 产出变更图。向下交接 [`to-architecture`](../to-architecture/SKILL.md)（轻量合层档直交 [`to-contract`](../to-contract/SKILL.md)）。

## Templates

- [User Story](templates/user-story/template.md) · [validation](templates/user-story/validation.md)（3C/INVEST，可选） · [稳定 ID 契约](../truth-mode/references/stable-id-contract.md)
