# L2 User Story 模板

本文件是 [四层事实模型](../../../truth-mode/references/governance-whitepaper.md)
当前模型唯一的 User Story 正文模板。

User Journey 拥有端到端流程图与决策点;User Story 按 SPIDR 从 Journey 纵向切出:

- **Path US**:锚定一条 `UJ-NN`,验收从触发直达用户可见成功终点的主干。
- **Rule US**:锚定一个或多个决策点 `UJ-NN.DXX`,验收该决策点产生的不同用户可见结局。
- **Data**:同一路径、同一结局下的参数组合留在本 Story 的 `EX-*` 行,不拆文件。
- **Interfaces**:不同角色或独立生命周期归各自 Journey,不在同一 Story 混写。

简单决策(单条拒绝或回滚)可不单独成文件,直接写成 Path US 的一条 AC,并在 AC 文字中
标注 `@UJ-NN.DXX`。

## 3C 与持久化边界

| 组成 | 在当前模型中的作用 | 是否写入 User Story |
|---|---|---|
| C1 Card | 简洁表达角色、目标、价值与关联 Outcome | 是 |
| C2 Conversation | 团队澄清范围、规则、例子和风险的持续对话 | 否;只把形成的稳定事实写回对应 owner |
| C3 Confirmation | 用 AC 与必要的具体实例(`EX-*`)定义可验收行为 | 是 |

使用本模板前后按 [validation.md](validation.md) 执行 Conversation、SPIDR 与 INVEST 验证,
但不得把勾选结果、评分或 Ready 状态复制进 SSOT。

## 可复制正文

文件名 `docs/user-story/US-NNNN-<slug>.md`。

````markdown
# US-NNNN:<角色获得的业务价值>

## 1. C1 Card

**As a** <明确业务角色>,
**I want** <角色要完成的业务目标>,
**so that** <角色获得的可观察价值>。

- **关联 Outcome**:[`OC-NNNN`](../outcome/OC-NNNN-<slug>.md)

## 2. 旅程锚点与切分类型

| 切分类型 | 锚点 |
|---|---|
| Path | [`UJ-NN`](../user-journey/NN-<slug>.md) |

Rule Story 的锚点行写成 `Rule` 加一个或多个 `UJ-NN.DXX`。

## 3. C3 Confirmation

### Acceptance Criteria

一条 AC 只写一条规则：前置条件可以“或”并列（同一结局），触发至多一个，系统响应可以多个要素但必须同时成立。

| AC ID | 规则名 | 前置条件 | 触发 | 系统响应 |
|---|---|---|---|---|
| `AC-01` | 主路径 | <适用业务条件；只差参数的组合写到 EX> | <唯一触发事件；纯状态驱动写 —> | <系统应当给出的确定结果> |
| `AC-02` | 规则 | [UJ-NN.DXX 状态] + <Δ 触发条件> | <唯一触发事件> | <系统应当给出的确定结果> |

出现第二个触发，或响应按条件分叉出不同结局时，拆成多条 AC；同时成立的多个响应要素保持一条 AC。

### Concrete Examples

每条 Rule AC 至少 1 条 EX；主路径 AC 按需。一个 EX 只说明一条 AC，说明的规则必须已写在所属 AC 正文。

| EX ID | AC | Given | When | Then |
|---|---|---|---|---|
| `EX-01` | `AC-02` | [UJ-NN.DXX 状态] + <Δ 触发条件> | <具体行为或事件> | <唯一预期结果> |
````

## 权威规则与门禁

- Story 三节结构、SPIDR `Path`/`Rule` 切分、`UJ-NN.DXX` 决策点覆盖、EARS 单规则 AC 粒度（`AC-XX`）与单场景实例（`EX-XX`）约束、平级防环禁互指及更新规则，统一以 [`to-story` `SKILL.md`](../../SKILL.md)、[validation.md](validation.md) 与[稳定 ID 契约](../../../truth-mode/references/stable-id-contract.md)为准，本模板不重复维护规则清单。
- 验收以 [validation.md](validation.md) 与人工/独立语义评审为准；若项目另有 `make story-check` 等自有门禁，按项目要求运行。
