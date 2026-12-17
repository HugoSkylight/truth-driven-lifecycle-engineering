# 形式化验证绑定细则（Quint 与 Lean 4）

常规有状态聚合与状态机默认由 `stateDiagram-v2` 与 `FT-* / PBT-*` 承接；**仅当用户显式要求或变更触及存量 `.qnt` / `.lean` 模型及其绑定面时**读取本文件。仓库存量 `.qnt` / `.lean` 模型持续受门禁强制保护，禁止擅自删除或削弱。

## Quint 形式化模型与 ITF 轨迹对账

仅针对高风险并发或跨节点异步协议且经用户显式要求时，才新建 `<slug>.qnt` 形式化模型。模型是状态机设计的可执行形式，不替代契约的状态图与验证账本：

- 头部声明 `// @contract: <slug>`、`// @sources: <生产路径>[, ...]`、`// @replay: <重放测试路径>`、`// @traces: <ITF轨迹glob>[, ...]`、`// @mutants: <去守卫动作>[, ...]`，可选 `// @invariant: <名称>`（缺省 `all_invariants`）与 `// @reverse: <Go模块根> :: <包路径> :: <测试正则>`。`@contract` 对应同目录 `<slug>-contract.md`；`@sources`、`@replay` 与 `@traces` 指向的路径必须存在，且 `@traces` 必须同时覆盖正向轨迹与 `*mutant*` 负向轨迹。
- 至少一条 `run <name>Test = ...` 可达性见证，证明主路径在模型里走得通，防止前置条件过窄造成空真通过；门禁同时做有界穷举 BFS 非终态死锁检查（`step` 无可用转移即判违例）。
- 涉及多个主体或作用域切换时，模型覆盖至少两个不同主体或作用域。用不变量验证切换前的遗留操作不会越过作用域边界。
- `@mutants` 登记的每个去守卫动作必须在有界穷举 BFS 内触发 `@invariant` 违例；守卫冗余或弱不变量不触发违例即门禁失败。
- `@replay` 测试用仓库的轨迹重放辅助把模型导出的 ITF 轨迹逐步驱动真实生产 owner 并对账状态；门禁同时逐状态校验入库 `@traces` 严格满足当前 `.qnt` 的 `init`、`step`、`@mutants` 与 `@invariant`，杜绝模型修改后静态轨迹漂移。配置 `@reverse` 时，门禁额外运行生产测试导出运行轨迹，反向验证真实代码轨迹是 `.qnt` 模型的合法带口吃精化（`Impl ⊆ Spec`）。
- 门禁要求 `@replay` 测试与 `@traces` 轨迹存在，因此 `.qnt` 与其重放测试/轨迹在同一变更中入库；重放测试的编写归 [`implement`](../../implement/SKILL.md)。

若消费仓库按[变更验证](../../implement/references/validation.md#gate-命令清单)接入了 Quint 形式化门禁，门禁监听 `.qnt`、`@replay` 测试、`@traces` 轨迹、`@sources` 与绑定的 `<slug>-contract.md` 变更，对受影响模型执行类型检查、`run ...Test` 见证、有界穷举 BFS（含死锁检查）、深层模拟、`@mutants` 必败核验、入库 `@traces` 对账及可选 `@reverse` 反向精化校验，并拦截跨 `<base>...HEAD` 删除模型或收窄存量 `@sources`、`@mutants` 与 `@reverse` 绑定（未接入时报 `NOT_RUN: 未接入 Quint 形式化检查`）。

## Lean 4 无界定理证明与生产代码向量对账

仅针对无界领域不变量（`INV-NN`）、纯函数算法等价性或任意长度列表/自然数的归纳证明且经用户显式要求时，才新建 `<slug>.lean` 形式化模型（与 `.qnt` 分工共存：`.qnt` 承接有界状态机与异步协议，`.lean` 承接无界数学证明）：

- 头部强制声明 `-- @contract: <slug>`、`-- @invariants: <domain>#INV-NN[, ...]`、`-- @sources: <生产路径>[, ...]`、`-- @theorems: <名称>[, ...]`、`-- @mutants: <名称>[, ...]`、`-- @vectors: <glob>[, ...]`、`-- @conformance: <Go模块根> :: <包路径> :: <测试正则>`。`@contract` 对应同目录 `<slug>-contract.md`；`@invariants` 锚点必须在 `docs/domain/<domain>.md` 的 `## 不变量` 节真实存在；`@sources`、`@vectors` 与 `@conformance` 指向的路径必须存在。
- 严禁 `sorry`、`admit`、`axiom`、`unsafe`、`implemented_by`、`extern` 等伪造证明手段；`lean --json` 输出中任何 `error` 或含 `sorry` 的警告均判失败。
- `@theorems` 声明的每个名称必须是模型中真实的 `theorem` 声明；`@mutants` 声明的每个名称必须是证明“破坏守卫后的变体违反不变量”的定理，防止空真通过。
- `@vectors` 指向的 JSON 向量由 `lean --run` 现场生成并逐字节比对入库版本，杜绝模型修改后静态向量漂移；`@conformance` 指向的 Go 测试读取向量并直接驱动真实生产 owner 对账，由 `implement` 编写维护。

若消费仓库按[变更验证](../../implement/references/validation.md#gate-命令清单)接入了 Lean 4 形式化门禁，门禁监听 `.lean`、`@sources`、`@vectors`、`@conformance`、绑定的 `<slug>-contract.md` 及引用的 `docs/domain/<domain>.md`（`@invariants`）变更，对受影响模型执行内核验算、L3 锚点闭合、必败反例见证、向量零漂移与生产实现对账，并拦截跨 `<base>...HEAD` 删除模型或收窄存量 `@sources`、`@theorems`、`@mutants` 与活跃 `@invariants` 锚点（未接入时报 `NOT_RUN: 未接入 Lean 4 形式化检查`）。
