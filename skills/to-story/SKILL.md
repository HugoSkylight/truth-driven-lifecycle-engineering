---
name: to-story
description: 按 SPIDR 把 Mission、Outcome 与 User Journey 切成 L2 User Story（`Path` 主干与 `Rule` 旁路，含 `AC` 与 `EX`）。新增或修改业务切片、决策点规则或验收标准时触发；不用于 L3/L4。
---

# To Story

进入设计时使用[共享设计方法](../truth-mode/references/design-method.md)，从项目绑定找到当前事实和责任人。

新增或修订本层 SSOT 时必须执行[跨层影响核查](../truth-mode/references/impact-audit.md)：修改前后图共同决定阅读范围，
相关层级全部核查，写权限与缺陷移交仍按本 skill 执行。

## 输入与顺序

1. 读取相关 Mission、Outcome 和 User Journey（含业务流程图 `UJ-NN.SXX` 与决策点 `UJ-NN.DXX`）；上游缺失或冲突时返回 [`to-outcome`](../to-outcome/SKILL.md)。
2. 按 Mike Cohn **SPIDR 方法**从 `UJ-NN` 纵向切分 `US-NNNN`：
   - **P — Paths（主干 `Path US`）**：每条 `UJ-NN` 先切出 1 条从触发直达用户可见成功终态的端到端主路径（锚定 `UJ-NN`）；主干 `AC` 只写标准通过路径，拒绝按水平步骤 `S01..S07` 横切成半截碎片。
   - **R — Rules（旁路 `Rule US`）**：在决策点 `UJ-NN.DXX` 触发且产生不同可见结局的业务规则，复杂场景拆为独立 `Rule US`（锚定一个或多个 `UJ-NN.DXX`，`EX` 的 `Given` 固定为 `[UJ-NN.DXX 状态] + Δ 条件`），简单流水线场景直接作为主干 `US` 内的旁路 `AC` 行（行内标注 `@UJ-NN.DXX`）。
   - **D — Data（表内 `EX`）**：同一路径、同一结局下的参数枚举组合留在 `US` 内部 `EX-XX` 表，不按笛卡尔积拆文件。
   - **I — Interfaces**：不同角色或独立生命周期交互归入各自 `UJ`。
3. 当决策点旁路规则、正常拒绝或主路径存在多种合理业务解释时，先向用户列出候选场景、取舍与影响，获得确认后再写入当前 owner。
4. L2 完整后，技术设计进入 [`to-architecture`](../to-architecture/SKILL.md)（若用户选择轻量合层档，也可直接进入 [`to-contract`](../to-contract/SKILL.md)）。

## Ownership rules

- User Story 固定三节。`## 1. C1 Card` 关联 `OC-NNNN`。`## 2. 旅程锚点与切分类型` 只有一条 `| 切分类型 | 锚点 |` 数据行，`Path` 指 `UJ-NN`，`Rule` 指 `UJ-NN.DXX`。`## 3. C3 Confirmation` 承载 `AC-XX` 表和按需填写的 `EX-XX` `Given / When / Then` 表。
- Story 的 `AC-*` 是业务规则与切片验收的唯一 L2 输出锚点，`EX-*` 是从属于某条 `AC-*` 的具体业务实例，不拥有独立业务事实，也不能替代 AC 表达完整规则。
- **平级不互指**：严禁任何 `US` 引用其他 `US-NNNN` 或 `UX-NN`；L2 对下游唯一输出锚点为 `US-NNNN/AC-XX`（及 `US-NNNN/EX-XX`）。面向界面的产品可在 L2 定义期与 `to-design` UX 原型（`docs/design/UX-NN`）并行迭代，互相校验决策分支与界面态，并在仓库维护 `docs/design/` 时由 `to-design` 完成 `UI/UX ↔ US/UJ` 双向交叉验证，但 `US` 正文只保留纯业务规则 `AC/EX`，不写布局与视觉样式细节，也不反向引用 `UX-NN`。
- AC 描述业务可观察结果，不指定服务、接口、表、文件、测试或 gate。
- 普通且唯一明确的 AC 不强制写实例；分支、组合、边界、失败、恢复、顺序/currentness 或高风险规则才需要 `EX-*`（实例唯一由表格承载）。
- 向下交接只传稳定 ID 指针；Story 不维护 `E2E-*`/`FT-*`/`PBT-*`、测试路径、执行结果或下游消费者清单。
- 一个 Story 可被多个 L4 Contract 引用；不要为了技术模块或水平工序机械拆 Story。

## AC 粒度规则（一条 AC = 一条 EARS 规则）

- 每条 AC 只承接一条规则：一组前置条件（不同条件可以“或”并列、同一结局）+ 至多一个触发 + 一组同时成立的系统响应；Rule AC 的前置条件必须引用其锚定的 `UJ-NN.DXX`。
- 出现第二条触发，或系统响应按条件分叉出不同结局（“否则 / 若失败则”）时，拆成多条 AC。
- 由多个要素组成、同时成立的响应（如“显示原因、范围与下一步”）保持一条 AC；只差参数或前置条件组合的场景留在 `EX-*`，不拆 AC。
- 一条规则只有一个 owner AC：写在它所属决策点的 Story；其他 Story 不重复书写同一规则。跨场景不变量与负向边界由 EARS 规则本身表达：需要多处成立的前提写进对应 `AC-XX` 的前置条件，不另设护栏节。
- 每条 Rule AC 至少 1 条 `EX-*`；主路径 AC 不强制。`EX-*` 只说明一条 AC，说明的规则必须已写在所属 AC 正文，不得夹带 AC 未定义的规则。
- 拆分或去重产生的新 AC 使用新编号（继续 `AC-NN` 递增），旧 ID 退役不复用，不使用 `AC-04a` 这类编号。
- 拆分时发现 Journey 缺少对应决策点或触发场景，先按单级向上移交 [`to-outcome`](../to-outcome/SKILL.md) 补决策点，不在 Story 内自造分支；当 `UJ-NN.DXX` 在流程图上已存在对应业务分支时，细化该分支下的具体前置条件、触发与系统响应属于 L2 `User Story`（`AC-XX` / `EX-XX`）的本职定义权，只要不新增或推翻 `UJ` 流程图拓扑，严禁向 `UJ`、`OC` 或 `MISSION.md` 倒灌括号补丁或实现恢复尾注。

## 三阶段闭环与缺陷移交

1. **上游语义裁决与 owner-local 验收**：先核对 Mission、Outcome、Journey（`UJ-NN.SXX`/`UJ-NN.DXX`）的直接承诺，再完成 Story 的 SPIDR 切分、3C 与 INVEST 业务场景自检（跨层独立设计评审统一在 L4 `to-contract` 收口时执行一次）；不得为迎合实现便利修改上游。
2. **candidate 下游同步**：只把已接受的 Story `US-NNNN/AC-XX`（及 `EX-XX`）与边界作为 candidate 交给 `to-architecture`（或轻量合层档下的 `to-contract`）；下游尚不存在或未同步不阻断 L2 接受，也不在 L2 维护 L3/L4 反向证明。
3. **跨层结构门禁闭环**：由本层检查每条 `UJ-NN` 至少 1 份 `Path US`、每个决策点 `UJ-NN.DXX` 已被 `Rule US` 或主干 `AC`（`@UJ-NN.DXX`）覆盖、Outcome/AC 闭合以及平级 `US` 零互指；下游形成后由其 owner 反向引用。发现直接上游承诺或旅程决策点缺陷时只切换到 [`to-outcome`](../to-outcome/SKILL.md) 修复并验收，再逐层返回，严禁在 Story 原地妥协；当 `UJ-NN.DXX` 在流程图上已存在对应业务分支时，细化该分支下的具体前置条件、触发与系统响应属于 L2 `User Story`（`AC-XX` / `EX-XX`）的本职定义权，只要不新增或推翻 `UJ` 流程图拓扑，严禁向 `UJ`、`OC` 或 `MISSION.md` 倒灌括号补丁或实现恢复尾注。

若业务选择仍无法由用户裁决，保留未决问题于 Issue/MR，不写入 User Story 占位文本。

## Design completion

使用 [3C/INVEST 与场景标准](templates/user-story/validation.md)完成语义检视，避免再建同义清单。
对当前切片选择能区分关键语义的具体场景；相同条件应得到一致业务判定，并能指出裁决它的
`US-NNNN/AC-XX`。预期无法确定时保留未决问题，不能为了写出可执行测试而补业务规则。

新增或改义 AC、含分支/组合/边界/失败/恢复/顺序与 currentness 的复杂语义时，按 [3C/INVEST 与场景标准](templates/user-story/validation.md)完成 `AC-*`/`EX-*` 的可证伪性与业务纯净性自检；业务内容仍由责任人裁决，只有 owner 的裁决可以改变 Story AC。

交付本层修订时同时产出变更图并控制规模，规则见 [`ship-workflow` SSOT MR](../ship-workflow/references/submit.md#ssot-mr改动-l1l4-设计文档)。

## Validation

- 每条 `UJ-NN` 有对应 `Path US` 主干闭环，每个 `UJ-NN.DXX` 决策点有 `Rule US` 或旁路 `AC` 覆盖。
- 每个 Story 满足 SPIDR 与 3C/INVEST，至少有可判定 AC，引用真实 `OC-NNNN` 与 `UJ-NN`/`UJ-NN.DXX`，且不引用其他 `US-NNNN`。
- 不把实施计划、优先级、Issue/MR 状态或测试结果写入 L2。
- 验证范围按[变更验证](../implement/references/validation.md)的任务类型与改动面选择。本层设计修订只要求 Story 结构、SPIDR/3C/INVEST 语义与受影响下游结构闭环；未改生产代码时不运行行为、现场或变异测试。
- 结构核对：优先运行仓库自有文档治理检查（未接入时报 `NOT_RUN`），并核对 Story 文件名/H1/三节必选结构（拒绝四节旧结构与 `Must / Never` 护栏节）、每份 Story 只声明一条
  `切分类型 | 锚点` 行、`Rule` 锚定的 `UJ-NN.DXX` 必须在 `## 3. C3 Confirmation` 中被引用、
  SPIDR `Path`/`Rule` 闭环与 `UJ-NN.DXX` 全覆盖、平级 `US` 防环禁互指、Outcome/AC 映射闭合，
  以及禁止 L3 路径与代码行号；无需在 CI 强绑插件校验二进制。
- 语义自检：按 SPIDR 与 3C/INVEST 检验端到端主干与决策点旁路 Story AC；拒绝按水平步骤横切或为满足实现便利篡改业务规则。
- 单规则结构：每条 AC 只有一个触发；系统响应的多个要素同时成立，不按条件分叉；出现第二个触发或分支结局必须拆 AC。
- 重复与归属：同一业务规则只出现在一个 owner AC；发现跨 Story 重复时先合并或删除复述，再继续拆分；跨 AC 不变量由涉及它的 `AC-XX` 前置条件各自表达，不再另设护栏。
- 拆分/去重 MR 给出旧 AC → 新 AC 的映射（拆分 1:N、合并 N:1），并逐对核对语义重复候选，不按分号数量或句长机械拆分。
- 缺陷移交与恢复：业务承诺或旅程步骤缺陷时切换至
  [`to-outcome`](../to-outcome/SKILL.md) 修复并重跑其验证，再逐层返回；向下交接至
  [`to-architecture`](../to-architecture/SKILL.md)（轻量合层档可直交 [`to-contract`](../to-contract/SKILL.md)）。

## Templates

- [User Story](templates/user-story/template.md)
- [User Story validation](templates/user-story/validation.md)
- 创建或改义 ID 时读取[稳定 ID 契约](../truth-mode/references/stable-id-contract.md)。
