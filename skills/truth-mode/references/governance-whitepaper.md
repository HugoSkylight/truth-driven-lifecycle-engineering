# 四层 SSOT 输出治理白皮书

## 目的

SSOT 不是一个大文件，也不是完整过程数据库。它要求每项长期事实在当前适用范围内只有一个
语义 owner，其他位置只能引用或派生。治理目标是让人和 Agent 能沿一条短链回答：现在应当
怎样、由谁决定、怎样验证。

## 通用核心与项目适配

共用四层事实模型、默认模板、稳定 ID、设计与验证方法。项目自己的 Mission、业务规则、
模型和 Contract 是输入与产物，不是通用 Harness 的特例分支。首次进入项目从
[项目绑定](project.md)定位术语、事实入口、治理角色及约束来源；适配不复制业务语义、业务
权限或批准状态，不分叉核心规则。已有事实直接引用，不要求每个任务新建四层文件。

认识、设计成熟度和正式权威分别判断。四类未知用于选择研究、访谈或原型，不成为新的 SSOT
状态字段；事实依赖向上，影响分析可以反查。L4 可直接引用 L2 AC，但不能绕过缺失的 L3。
发现与判断纪律由[共享设计方法](design-method.md)拥有，具体层的完成条件由对应 `to-*` 拥有。

## Authority model

```text
Mission (MIS-*)
  ↓
Outcome (OC-NNNN) / User Journey (UJ-NN, 含业务流程图 UJ-NN.SXX / UJ-NN.DXX)
  ↓
User Story (SPIDR: Path 主干 US + Rule 旁路 US + AC-XX / EX-XX)
  ├→ (与 UJ/US 并行探索收敛、分槽落盘) L2 UX Prototype (UX-NN, docs/design/: 静态 HTML + 视觉设计图) ⇄ DESIGN.md (UI 设计系统 + CSS :root)
  ↓
Domain (模型与不变量) / ownership.md 登记的深模块 Module (## Seams)
  ↓
L4 Coding Design Contract (1:N 单 Owner 薄黑盒: 按需 <<seam>> 类图/状态图/时序图 + FT / PBT；跨载体 E2E 归 L3 system-overview)
  ↓
Delivery DAG → Red-first 实现与三层 Proof → production E2E
```

| Surface | 拥有 | 不拥有 |
|---|---|---|
| L1 Mission | 产品存在目的、长期承诺、使命级边界 | 功能、架构、计划 |
| L2 Outcome/Journey | 可观察结果、计算口径、端到端旅程边界与内嵌业务流程图（`UJ-NN.DXX`） | 下游 `US-NNNN` 引用、技术方案 |
| L2 User Story | SPIDR `Path` 主干与 `Rule` 决策点旁路故事、`AC-XX` 及从属 `EX-XX` 实例 | 跨 `US` 平级互指、护栏式的第二套规则表、module、接口、测试实现 |
| L2 UX Prototype (`docs/design/`) | 信息架构、视图边界、空间布局、交互流与前端界面态（定稿静态 HTML 与/或视觉设计图资产） | 业务规则判定（归 `US`）、后端接口/状态机（归 L3/L4）、探索期 `/tmp` 抛弃草稿 |
| UI Design System (`docs/design/DESIGN.md` + CSS `:root`) | 由 UX 语境驱动的跨页视觉 token、排版/间距/圆角标尺、组件契约与动效不变量 | 单条 `US/AC` 业务规则、后端契约、页面一次性业务流程 |
| L3 Domain | 事实 owner、聚合/值对象模型、`## 不变量`、本地业务规则 | repo path、实现状态、跨接缝调用细节 |
| L3 module architecture | `docs/architecture/ownership.md` 登记的深模块职责边界、运行载体 `Root` 列、共用运行载体模块的 `owned` 目录声明、组件选型命名空间、4 列 `## Seams` 表（提供方单源定义领域事实、内部消费方写 `<peer>#<peer-seam>` 指针） | 方法签名、测试 symbol、运行日志 |
| L4 Contract | 单 Owner `1:N` 聚合/状态机契约、不变量与禁止漂移、按需 `<<seam>>` 类图/状态图/时序图（数据流转）、`FT/PBT` 账本 | 源码路径、`Test*` 符号、存储表列、Unit 状态、运行日志、审批历史 |
| Code/schema/test/gate | 当前实现事实、按深模块分层的源码目录与持续符合性控制 | 改写上游语义 |
| Ops | 当前部署和运行 observation | 产品或设计规范 |
| Issue/MR/Milestone | 需求、计划、进度、评审与当次结果 | 长期产品/系统事实 |
## 历史与当前规范

当前规则与仍有效的外部约束归唯一 owner；变更原因和取舍随对应 commit 或 MR 保存，历史版本由
Git 保留。下游必须引用当前直接上游，不以历史讨论代替 `Contract → L3 <module>#<seam> + L2 US-NNNN/AC-XX`
或 `L3 → L2 US-NNNN/AC-XX`。历史与当前 owner 冲突时，回 owner 裁决，不按记录时间自动选边。

## Layer production

### Outcome and Journey

Outcome 固定一个主要受益者的一种可观察状态变化、计算口径和达标条件。Journey 固定一个角色从起点到终点的旅程边界、内嵌业务流程图（`UJ-NN.SXX` 步骤与 `UJ-NN.DXX` 决策分叉点）及 Outcome 对齐。Journey 严禁反向引用 `US-NNNN`。

### User Story (SPIDR)

User Story 从 `UJ-NN` 按 SPIDR 纵向切出端到端主干 `Path US`（锚定 `UJ-NN`）与决策点旁路 `Rule US`（锚定 `UJ-NN.DXX`）。用可二元判定的 EARS `AC-XX`（前置条件 / 触发 / 系统响应）承载业务规则与负向边界，并按需配 `EX-XX` 实例表。Story 固定三节（`C1 Card`、`旅程锚点与切分类型`、`C3 Confirmation`），跨场景不变量由相关 `AC` 的前置条件表达。`US` 与 `US` 之间严禁平级互指，L2 对下游输出 `US-NNNN/AC-XX` 与 `US-NNNN/EX-XX` 锚点。

### UX Prototype and UI Design System

产品定义期内，`UJ`、`US`、`UX`（定稿原型）与 `UI`（`DESIGN.md`）**并行探索收敛、定稿分槽落盘**：探索期抛弃式多方案草稿留在仓外 `/tmp/`；评审定稿的胜出原型升格落仓 `docs/design/UX-NN-<slug>.md` 及同目录资产，支持**可渲染静态 HTML 原型**与**定稿视觉设计图资产**双形态共存按需选用（外部 Figma/Stitch 只读链接不能作为仓内唯一真源）。`UX-NN` 单向锚定 `UJ-NN` 与 `US-NNNN/AC-XX〔规则名〕`，不复写规则正文，也不反向被 `UJ`/`US` 引用。**双向交叉验证（`UI/UX == US/UJ`）**保持文件指针单向无环的同时强制语义闭合：正向覆盖（`US/UJ → UI/UX`）要求范围内用户可见 `UJ` 步骤/决策点与 `US-NNNN/AC-XX` 全部承接或显式标 `non-ui`；反向核对（`UI/UX → US/UJ`）要求原型中的业务入口、操作与分支均回溯至已接受上游且口径一致（零无主幽灵功能）；`UX ↔ DESIGN.md` 闭合原型所用 token 与组件。`DESIGN.md` 的设计语义源于 UX 语境（`MISSION`、`UJ` 角色与高频场景、`docs/design/UX-NN` 定稿原型与 `ux-acceptance` 体验反馈），而非从单条 `US/AC` 机械派生；首次从核心原型提炼跨页规范进入 `DESIGN.md` 与 CSS `:root`，后续新原型反向复用并双向收敛。运行时视觉 token 真源仍为各 surface 绑定的 CSS `:root`。

### Domain and Deep Modules

Domain 确定事实 owner、领域模型、原子编号 `## 不变量`（``- `INV-NN`：<单条领域不变量>``，一条只写一条规则）与对齐 `US-NNNN/AC-XX` 的本地业务规则；`docs/architecture/ownership.md` 与 `docs/architecture/modules/*.md` 维护登记的深模块；多个 carrier 共用运行载体时，模块页用 `owned` 行声明代码目录根；模块页另维护 4 列 `## Seams` 表（`<module>#<seam>`）：`produces` 行与 `consumes | external:<name>` 行单源定义跨接缝领域事实，内部 `consumes` 行第 4 列只写上游提供方接缝指针 `` `<peer>#<peer-seam>` ``（禁散文双写），若接入 Tier 3 `ssot-lint ownership` 会强制双向闭合。跨接缝的数据与调用流转统一在 L4 Contract 的按需 `sequenceDiagram` 中表达。

### L4 Contract: UML + Sequence → E2E + FT + PBT

每份 L4 Contract（`docs/contracts/<module>/<slug>-contract.md`）归属唯一 1 个 L3 深模块，按独立聚合、正交状态机或独立协议栈作 `1 : N` 拆分。先通过 `UML classDiagram`（必选，标 `<<seam>>`）、`stateDiagram-v2`（有状态聚合必画）与 `sequenceDiagram`（多步跨接缝协作必画，含 `alt/critical`）表达设计，再导出三类验证账本：

- `E2E-*`：承接 `Path US` Walking Skeleton、跨模块级联 `Rule US` 与系统级端到端 `AC` 场景；
- `FT-*`：承接每个 `<<seam>>` 的正向基线、单模块 `Rule US + EX`、界面/接缝可见结果的 `AC` 场景与时序图 `alt/critical` 恢复分支；
- `PBT-*`：按需承接 `Domain` `## 不变量`（`INV-NN`）、状态机合法性、状态/领域不变量类 `AC` 及幂等性/代际单调性/失败原子回滚（采用 Go `rapid`、Python `hypothesis`、TS `fast-check`、Rust `proptest` 四语言原生库）。

向上闭环链为：

```text
@covers(<contract>/(FT|PBT)-NN | E2E-NN) → <contract>/(FT|PBT)-NN → <module>#<seam> + US-NNNN/AC-XX (EX-XX) → UJ-NN (.DXX / .SXX) → OC-NNNN → MIS-*
```
## Current facts instead of Evidence objects

Gate 直接读取当前事实：

- Git diff、目标分支与当前 head；
- 项目原生 Issue、blocking link、MR 与 pipeline 状态；
- Contract、源码、schema、测试定义；
- 测试命令输出、服务启动、真实配置和 Ops readback。

运行结果可以保留在 CI job、项目协作记录或 Ops 系统中，但治理层不再创建 Evidence JSON、schema、
semantic digest、currentness 数据库或固定版本兼容层。一个检查器不能通过生成并校验自己的状态
对象来证明系统正确。

## Change and recovery

新增需求自顶向下推导；已有任务从当前 owner 开始，按[影响核查](impact-audit.md)读取修改前后图中的相关层级。
核查范围不授予跨层写权限；失败时按最小 owner 范围处理：

| 观察 | 直接处理 |
|---|---|
| 编译或测试失败 | 在当前 Unit 按 Contract 修实现 |
| `E2E/FT/PBT` 与契约无法同时满足 | 停止相关 Unit，修订 L4 Contract |
| Contract 与 module `## Seams` / Domain 冲突 | 返回 L3 owner |
| L3 无法满足 `US-NNNN/AC-XX` | 返回 L2 owner |
| Harness false green/false negative | 修 Harness/gate，不自动改产品 SSOT |
| 环境、权限或宿主缺失 | 报环境错误，只停止依赖该环境的验收 |

历史由 Git 与 Issue/MR 保存。当前 owner 原位更新，不维护 v1/v2 双轨；新建和修改面立即
遵守当前结构，存量以 changed/new ratchet 渐进收敛。

## Harness boundary

TDLE 插件与业务仓库 CI 保持解耦，工具职责一分为二：

- **本地 Agent 运行时（插件内置 `ssotctl`）**：仅服务开发者/Agent 本地协作（`peer` 多 Harness 调度、`retro sessions` 跨 Harness 会话索引、`setup` 本地环境体检、`init` / `version`）；不强绑目标业务仓，不读取业务仓 CI 配置文件；
- **可选独立中立 Linter（`ssot-lint`，仅重度契约仓 Tier 3 按需选用）**：独立于 TDLE 插件分发，按需检查 L4 契约与 `@covers` 闭合（`ssot-lint contract`）、实施就绪度（`ssot-lint readiness`）、生产目录归属与接缝闭合（`ssot-lint ownership`）、跨文件 AC 标题对齐（`ssot-lint ac-titles`）与薄弱测试扫描（`ssot-lint scan weak-tests`）。轻/中规模项目优先固化业界标准工具（见[分层 CI 护栏配方](../../implement/references/ci-guardrails.md)），无需接入 `ssot-lint`。

无论哪类工具，都不批准语义、不保存第二状态、不写协作载体、不认领 Worker、不调度 Executor、不 merge。
自动 Executor 和跨模型裁决只有在产生真实需求并单独设计授权边界后才引入。

项目 skill、gate、检查脚本与指令条款都可退役，存在不等于仍必要。退役理由、被移除能力和承接方式
（无承接、按需执行或其他机制承接）随对应 commit 或 MR 保存；同时迁移活动消费者、清理兼容入口与
悬空链接，保持 skill 对称与链接完整性。能力再次成为真实需求时优先补实际 owner 或测试，不凭历史恢复整套手册。

## Persona prompt 的治理地位

`SKILL.md` 拥有阶段顺序、何时派发、输入范围、fallback 和综合责任；同一 skill 的
`references/personas/*.md` 仅用于必要的隔离执行角色（如 `implement` 并行委派编码 Unit 时的 `contract-coder`），每份使用中文规则正文，保留
`You are the ...` 角色名、代码标识符、路径与固定输出字段，统一包含 `## Owns`、
`## Review/Work for`、`## Does not own`、`## Return`。设计期独立评审统一收敛在 L4 `design-review`（1 次），实施期独立评审统一收敛在确定性门禁通过后的 `code-review`：完整单 Unit direct MR 评审本 Unit diff 1 轮；同一 US 或完整功能拆成 Unit MR 树时只评审根 MR 完整 diff 1 轮，风险触发的正式变异同样在该完整 diff 上执行一次。Unit MR 保留 Red-first、行为收绿、执行者本地简化和确定性门禁，不逐个派发 Reviewer；评审修复以新提交落在集成分支。完整评审后，按 [code-review](../../code-review/SKILL.md) 的触发条件对修复增量做一次有界复审。不在中间层或代码清理阶段重复派发 Reviewer Persona。

调用者派发前必须读取全文，把完整内容与当前事实指针、精确范围、输出要求原样传递，
不得从记忆概述。Persona 只分配执行职责，不拥有 L1-L4 事实、不批准语义，不授予写面、
外送源码、commit、merge 或 deploy 权限。`agents/openai.yaml` 仍只是 UI/默认入口，
不承载 Persona 正文。

不新增 `.agents/roles/**`、SwarmForge constitution、handoff daemon、dashboard、worktree
topology 或第二看板；GitLab Issue/MR、Delivery DAG 与项目 interaction gates 继续拥有
过程和授权。Persona 数量不构成多模型或独立验收证据，结果由主 Skill 综合而非投票定事实。

## Acceptance layers

1. **静态层**：文档治理、结构、lint/type/build 干净。
2. **行为层**：owner-native FT、Contract test 与 full-mock/逐模块替换测试通过。
3. **系统层**：真实服务启动，production composition 无内部 fake，真实配置 E2E/UAT 到业务终态。

当前层未通过不得进入下一层。不适用项必须说明原因；单元测试全绿不能代替系统层。
