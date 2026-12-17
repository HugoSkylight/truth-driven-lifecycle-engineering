# L2 User Journey 模板

用于编写 `docs/user-journey/NN-<slug>.md`。一个文件只描述一个主要角色在一个明确业务
情境中,为完成一个真实目标而经历的端到端旅程,以及旅程中改变结局的决策点。

Journey 节点与单向消费者边界由
[四层事实模型](../../../truth-mode/references/governance-whitepaper.md) 治理。

User Journey 采用 Outside-In 视角:流程图只画用户能感知的步骤(`UJ-NN.SXX`)与产生不同
用户可见结局的决策点(`UJ-NN.DXX`)。决策点上的业务规则由下游 `Rule` User Story 拥有;
Journey 不写规则正文、不写 AC,也不反向列出 User Story。

## Markdown 骨架

````markdown
# UJ-NN:<主要角色完成的端到端目标>

## 1. 基本信息

| 项目 | 内容 |
|---|---|
| 旅程编号 | `UJ-NN` |
| 主要角色 | <一种用户或业务角色> |
| 使命引用 | [`MIS-XXX@<major.minor>`](../MISSION.md) |
| 关联 Outcome | [`OC-NNNN`](../outcome/OC-NNNN-<slug>.md)、... |
| 体验负责人 | <拥有该旅程体验语义最终解释权的产品角色> |
| 适用范围 | <长期适用的用户群体、地区、渠道或业务情境> |

## 2. 旅程边界

- **起点**:<用户能够感知的开始状态>。
- **成功终点**:<用户能够确认真实目标已经完成的状态>。
- **未完成终点**:<无法完成时,用户最终能够理解并采取下一步的状态>。
- **不在本旅程内**:<长期由相邻 Journey 或外部责任方拥有的体验边界>。

## 3. 业务流程图与决策点

```mermaid
flowchart TD
    S01["UJ-NN.S01 <用户步骤>"] --> D01{"UJ-NN.D01 <用户可见的判断>?"}
    D01 -->|是| S02["UJ-NN.S02 <用户步骤>"]
    D01 -->|否| S03["UJ-NN.S03 <未完成终点>"]
```

| 节点 | 类型 | 说明 |
|---|---|---|
| `UJ-NN.S01` | step | <用户在本步骤做什么、看到什么> |
| `UJ-NN.D01` | decision | <改变用户可见结局的判断，分支与终点见上方流程图> |
| `UJ-NN.S02` | step | <用户步骤> |
| `UJ-NN.S03` | step | <用户步骤> |

## 4. Outcome 对齐

| Outcome | 受影响节点 | 可观察的用户行为信号 |
|---|---|---|
| `OC-NNNN` | `UJ-NN.S01`、`UJ-NN.D01`、`UJ-NN.S02` | <说明这些节点如何影响 Outcome,不复制公式和门槛> |
````

## 机械规则（`make outcome-check`）

- 四个二级标题按上面顺序各出现一次且非空，直接链接 `MISSION.md`，不得出现 `US-NNNN`。
- 第 3 节恰好一个 `flowchart TD` Mermaid 图。步骤节点用方括号 `S01["UJ-NN.S01 ..."]`，决策
  节点用花括号 `D01{"UJ-NN.D01 ..."}` 且至少有两条分支出边；图中节点集合与节点表集合完全相同。
- 节点表必须含 3 列表头 `| 节点 | 类型 | 说明 |`，每个 `UJ-NN.SXX` / `UJ-NN.DXX` 恰一行，
  `类型` 只能是 `step` 或 `decision`，与 ID 的 `S` / `D` 前缀一致；至少一个 step。节点表不设
  「结局」列：步骤转移、决策分支与终点唯一由流程图出边承载。新增或改写的节点行第 3 列「说明」
  长度不得超过 200 字符（`--against` 增量校验强制）。
- 第 4 节覆盖全部节点（含决策点）；表中 Outcome 必须已在基本信息中声明，基本信息声明的
  每个 Outcome 至少影响一个节点。

## 节点判定

- **步骤 `SXX`**:用户实际经历、能感知完成的阶段;以用户活动命名,不以产品组件或内部
  流程命名。
- **决策点 `DXX`**:只有当分支产生用户可见的不同结局(继续、受限、恢复、放弃)时才画;
  纯内部技术重试不画。每个决策点由下游一份 `Rule` User Story 锚定,或由 `Path` User Story
  的 AC 行以 `@UJ-NN.DXX` 覆盖(`make story-check` 强制)。
- 节点 ID 遵守[稳定 ID 契约](../../../truth-mode/references/stable-id-contract.md):身份由用户
  阶段或判断的业务含义决定,不由图中位置决定;语义改变时分配新 ID。

## 层级纯净性

- 一个 Journey 只表达一种旅程视图;User Journey 单向引用 Mission 与 Outcome,不维护下游
  User Story、Milestone 或 Release Slice 的 ID 或反向清单。
- Outcome 拥有结果指标、公式和达标门槛;Journey 只描述用户行为信号。
- 不写 Must、Never、Given-When-Then、AC、测试 ID 或 evidence 路径。
- 不写页面方案、服务、协议、数据库、字段、代码、文件路径、测试或 gate。
- 不写用户画像大段、体验心理表、情绪曲线或端到端体验总结;已接受的用户需要直接体现为
  节点说明。
- 不写 Issue、MR、计划、优先级、进度、评审记录、访谈记录或研究过程。

## 更新规则

- 不改变角色、目标或边界的文字澄清,保留 Journey ID。
- 主要角色、端到端目标、起点或终点发生本质变化时创建新的 Journey ID。
- Git 保存历史;Journey 文件不增加修订日志、研究记录或旧版本正文。
