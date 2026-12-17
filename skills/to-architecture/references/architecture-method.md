# L3 架构设计方法

用于 `to-architecture` 中存在实质 responsibility、interface、owner 或 module shape 取舍的任务。简单且既有
边界清晰的变更直接复用当前 L3，不为执行本方法机械制造候选。

## 理解现状

从当前 L2 锚点追踪完整业务切片：

1. 识别业务触发、终态和必须保持的规则；从已接受的 `US-NNNN/AC-XX` 与适用的 `EX-XX` 读取 consumer 场景，
   只引用其稳定 ID，不复制 Given/When/Then 正文。
2. 定位 canonical data/state、唯一 owner 和 `## 不变量` 的原子编号 `INV-NN`（一条只写一条规则）。
3. 对存在跨进程/跨服务流转的链路追踪 producer、consumer、`<module>#<seam>`、ordering、currentness、失败和恢复（单模块内部计算不画假数据流）。
4. 定位现有深模块 carrier、4 列 `## Seams` 与依赖方向。
5. 对反直觉的既有边界按需追溯 Git 历史与原始 commit/MR；仍有效的约束以当前 L2/L3 owner 为准。

L3 模块页不写 package、类型签名、实现步骤或子包级路径前缀表；物理归属由 `ownership.md` 的 `Root` 列派生，多个 carrier 共用运行载体时由各模块页的 `owned` 行声明目录根。文件名、服务清单和部署拓扑不能代替责任模型。无法从当前事实解释业务责任归属时，
先补齐直接 owner；不能凭候选架构补写缺失的 L2 语义。发现缺失或冲突的业务合法性、完成条件或
实例边界时，按单级移交返回 `to-story`，不得由 L3 直接改写 L2。

## 先写 consumer 视角

在画内部组件前，先用两到三个真实业务场景回答；场景来自 L2 `AC-*`/`EX-*` 指针，L3 不复制实例正文：

- consumer 提供什么 intent、value 或 event；
- consumer 必须知道哪些条件、顺序和错误；
- owner 返回或发布什么结果；
- 重复、失败或部分完成时由谁恢复（端到端业务终态 readback 链路由 L4 的 `sequenceDiagram` 与 `E2E` 证明）。

从这些场景推导 owner、模型、seam 和依赖方向。不能先按内部执行阶段拆组件，再要求 consumer
协调 `load → validate → transform → save` 等内部步骤。Adapter 只能调用 owner 并翻译结果，不得
重新回答 owner 已裁决的业务判断；多个 consumer 重复同一判断时返回 L3 重新划分责任。

## 生成结构候选

只有存在实质架构取舍时才生成候选。至少比较两个结构不同的整体形状；候选必须改变 owner、模块
边界、seam 或复杂度归属，命名变化和同一方案的参数变化不算独立候选。

每个候选使用相同结构，便于比较：

- consumer 场景；
- owner、canonical model 和不变量；
- module map 与依赖方向；
- 4 列 `## Seams`：`produces` 与 `consumes | external:<name>` 行单源写传递的领域事实，内部 `consumes` 行只写 `<peer>#<peer-seam>` 指针；顺序、当前性、错误和恢复仍在 L3 语义内说明；
- 对 consumer 暴露的复杂度与 owner 隐藏的复杂度；
- 已知风险和会使该候选失效的条件。

## 筛除错误形状

综合前逐项检查以下反模式。命中任一项时，修改或淘汰候选，不能只补说明文字。

检查时假设下一个贡献者是 agent：只看自己打开的文件，照抄最近的既有写法，走最短能通过检查的
路径。优先选择从单个文件看来正确的改动对整个仓库也正确的形状。

### 浅模块

公开 seam 很大，但隐藏的复杂度很少。典型表现：

- consumer 必须协调多个方法才能完成一个业务操作；
- 公开选项暴露内部阶段或实现选择；
- consumer 学会 interface 后仍必须理解 owner 的内部规则。

优先把完整能力收回真正 owner，以较小 seam 隐藏更多规则。深模块不等于深调用链；深模块集中
复杂度，深调用链把理解分散到多层。

### 信息泄漏

同一 representation、policy、protocol 或业务判断出现在多个模块，变化时需要协调修改。transport、
wire、storage 和 framework 形状不得直接成为跨模块领域模型；在边界内转换为 owner 拥有的模型。

### 按时序拆模块

不能只按执行顺序拆分 owner。发生时间不同但保护同一模型和不变量的行为，应由同一责任边界裁决。
按时序拆分导致 representation 和校验规则跨多个 seam 重复时，重新按知识与 ownership 聚合。

### 按进程或部署单元聚合

同一个服务、同一个进程或同一套部署单元不构成聚合依据。承载多个 Context 或 Capability 的事实
只有在共享必须原子提交的 canonical state、同一不变量，或隐藏同一个设计决策（Parnas 1972）时
才进同一个 carrier；否则按共享状态与消费者拆成多个 carrier。

聚合边界是信息隐藏边界：判断依据是变化时谁必须一起改、哪组状态必须在同一事务内提交，
而不是代码放在哪个进程里。

### 纯透传 seam

seam 只以相同形状转发参数，且不增加 policy、translation、ownership、currentness 或恢复责任时，
删除该层或把责任移到能够完成业务操作的 owner。

### 手工同步清单

同一组条目（状态闭集、错误码、能力项、路由或 carrier 列表）在多个模块各自维护，新增一项必须
逐处修改。只看到其中一处的贡献者只会改那一处，清单随之分叉。

保留一个 owner 持有的清单，其余视图从它派生；确实无法派生时，在 L4 契约中要求检查在清单不一致时
失败。

## 模块页与 4 列 `## Seams` 写作规范

模块页固定包含 `Carrier/Context/Capability/Runtime` metadata 及三节（`Ownership`、`Module architecture`、`Seams`，不写尾部 `## E2E topology` 散文）：

- **`Module architecture` 代码归属**：单模块载体默认整棵 `<Root>/**` 归属该模块，无需声明；多个 carrier 共用运行载体时，每页写 ``| owned | `<Root>/<目录>/**` |`` 声明目录根（不写子包前缀表，入口/共享底层包/组合根不归属任一模块）。缺 `owned` 行由 `<ssotctl> verify architecture` 报 `module.owned-missing`。
- **4 列 `## Seams` 对等表** `| Direction | Peer carrier | Seam | Value / Fact |`：
  - `Direction` ∈ `produces | consumes`；A `produces` 给 B 时 B 必有 `consumes` A；`Seam` 为本模块唯一 kebab-case 名，下游以 `<module>#<seam>` 引用。
  - **提供方与外部接缝单源定义**：`produces` 行与 `Peer carrier == external:<name>` 行在第 4 列用一句话写清领域事实（非空、非 `-`、禁仅写指针），不写 `Currentness`/`Error`/`Scope` 套话列。
  - **内部消费方单源指针引用**：内部 `consumes` 行第 4 列禁止抄散文，必须只写上游单源指针 `` `<peer>#<peer-seam>` ``（多条以 `、` 分隔），由 `<ssotctl> verify architecture` 双向强制闭合；改指针前若旧散文含重要限定词，先合入对端 `produces` 的 `Value / Fact`。

## 模块设计质量检查清单

Interface 是调用者必须知道的完整契约（值语义、不变量、顺序、当前性、错误、配置约束与恢复责任），不只是类型名。每次变更核对六问：

- 相同业务判断、representation、policy 或 protocol 是否泄漏到多个 consumer；
- 模块是否以较小 seam 隐藏足够复杂度，而非要求调用者协调内部阶段；
- 边界是否按知识和 ownership 形成，而非只按执行时序拆分；
- seam 是否增加 policy、translation、ownership 或恢复责任，而非纯透传；
- 每个失败、顺序、当前性、共享状态和恢复场景是否有明确 owner；
- 从业务触发到终态 readback 的链路由 L4 `sequenceDiagram` 与 `E2E` 验收（见 [`to-contract` 三节契约结构](../../to-contract/SKILL.md#三节极简契约结构contract-shape)），不在 L3 重复验收。

## 综合决定

当前主 Agent 负责综合，模型数量和投票结果不能产生项目事实。按以下顺序选择：

1. 忠实承接 L2，且每个事实和恢复动作只有一个 owner。
2. consumer 通过较小 seam 获得完整业务能力，不重建 producer 语义。
3. canonical state 和不变量只有一个真源，其他视图可派生。
4. 错误、顺序、当前性、重复和部分完成均有明确责任。
5. 变化局部化，协议、存储和框架细节不会泄漏给相邻 owner。
存在真实取舍时，在项目允许的评审载体中记录至少一个被拒绝的整体形状，以及它向 consumer 暴露
和隐藏的复杂度。L3 SSOT 只保存最终有效设计，不保存候选、评分、模型投票或审批历史。

## 用下游摩擦触发重设计

单个实现细节不推翻架构。出现以下重复模式时，返回 L3 重新理解和设计：

- 不同 consumer 出现同形 workaround 或重复业务判断；
- 多个调用者必须了解 owner 的内部顺序或协议规则；
- L4 类型持续需要逃生口、模糊 optional 字段或越过 owner 的接口；
- 多个独立失败场景都要求在错误 owner 中增加特殊分支；
- 纯透传层和调用链持续增长，却没有隐藏新的复杂度。

重设计时把新约束视为初始条件。先删除错误 seam、重复状态或不必要的层，再增加新的 owner 或模块。
若新约束改变业务合法性、完成条件或业务责任，返回 L2，而不是在 L3 默选。

## 方法来源

- Parnas, D. L. (1972). *On the Criteria To Be Used in Decomposing Systems into Modules*：
  按信息隐藏拆模块，不按执行步骤或进程边界拆。
- Ousterhout, J. (2018). *A Philosophy of Software Design*：浅模块与信息泄漏两项反模式的主要来源；
  按时序拆模块与纯透传 seam 也按同一信息隐藏标准判断。
