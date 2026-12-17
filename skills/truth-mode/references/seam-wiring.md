# L3→L4 接缝与设计图映射规范

本参考拥有 L3 深模块 `## Seams` 接缝级对等表与 L4 `UML classDiagram <<seam>>` + `E2E/FT/PBT` 验证账本的映射格式与验收边界。L3 定义深模块职责边界与模块间对等接缝；L4 通过标准 UML 设计图将接缝编译为可执行的验证账本。

## 1. L3 模块 `## Seams` 4 列极简表

每个 L3 深模块（`docs/architecture/modules/<module>.md`，与 `docs/architecture/ownership.md` 登记闭集一致，slug 固定）的 `## Seams` 节是该模块跨边界交互的完整清单。无跨模块接缝时正文恰为 `无`。

表头固定为 4 列：

```markdown
| Direction | Peer carrier | Seam | Value / Fact |
|---|---|---|---|
```

- `Direction`：取值闭集为 `produces` 或 `consumes`。每条 seam 是一个方向上的一次传递：模块 A `consumes` 模块 B 时，模块 B 必须在自身 `## Seams` 表至少声明一行 `produces` 指向模块 A，并由 A 的 `consumes` 行第 4 列精确引用该 `<peer>#<peer-seam>`（接入 Tier 3 `ssot-lint ownership` 时强制校验接缝级双向闭合）。
- `Peer carrier`：对端 L3 深模块 slug，或外部系统 `external:<name>`。
- `Seam`：本模块内唯一的小写 kebab-case 接缝名（如 `consume-order-events`）。下游 L4 Contract 统一以 `<module>#<seam>` 引用该接缝。
- `Value / Fact` 按方向与 peer 分两类，构成单源定义/指针引用分工：
  - **提供方与外部接缝单源定义**。`Direction == produces` 的行与 `Peer carrier == external:<name>` 的行，是跨接缝领域事实的唯一 owner。用一句话写明传递的领域事实或命令/事件语义，禁止留空、填写 `-`、只写 `<carrier>#<seam>` 指针或使用模板套话。
  - **内部消费方单源指针引用**：`Direction == consumes` 且 `Peer carrier` 为内部模块 `` `<peer>` `` 的行，第 4 列禁止抄写散文，必须且只能写上游提供方单源接缝引用 `` `<peer>#<peer-seam>` ``（确需引用同 peer 多条上游接缝时以 `、` 分隔多个指针）。`<peer-seam>` 必须是 `<peer>.md` 中存在、方向为 `produces`、对端为本模块的 seam；每条内部 `produces` 行至少被目标模块的一条 `consumes` 行精确引用。
  - 改写内部 `consumes` 前先核对：原散文若含有对端 `produces` 行漏写的重要事实限定词，先合入对端 `produces` 的 `Value / Fact`，再把本行改为指针引用。

## 2. L4 契约承接：`UML classDiagram <<seam>>` 与三类验证账本

每份 L4 契约（`docs/contracts/<module>/<slug>-contract.md`）向上绑定唯一 `L3 module`，在 `## 1. 契约边界` 的 `Seams` 元数据中列出本契约承接的 `<module>#<seam>` 集合，并在 `## 2. 设计图` 与 `## 3. 验证账本` 中完成闭合：

1. **`UML classDiagram`（必选）**：
   - 对外暴露或消费的接缝接口类必须标注 `<<seam>>`（或 `<<interface>>`），写出真实方法签名、入参类型与返回错误类型。
   - 定义聚合根、实体、值对象字段类型与枚举闭集（供 `PBT` 的 `ForAll` 生成器采样）。
2. **正向基线 `FT-*` 硬约束**：
   - `classDiagram` 中每个标 `<<seam>>` 的类，必须至少被 `### FT` 表中 1 行 `FT-*` 的「Seam 与上游锚点」列点名，验证该接缝在正常输入下的提交与读回基线；
   - `FT-*` 的「Seam 与上游锚点」列只允许填写 `US-NNNN/AC-XX`、`US-NNNN/EX-XX`、类图类名、`<module>#<seam>`，以及 `sequenceDiagram` 中的 `alt:` / `critical:` 分支标签。
3. **按需状态图与时序图咬合**：
   - 有状态聚合必画 `stateDiagram-v2`，其状态闭集与迁移事件直接对应 `FT-*` 的 `Given/Then` 状态命名与 `PBT-*` 的 `ForAll` 事件序列；
   - 多步跨接缝协作与数据流转按需画 `sequenceDiagram`（对端在 `participant` 中体现，含 `alt` 旁路与 `critical` 原子提交/回滚），主干流导出 `E2E-*`，每个 `alt / critical` 分支导出对应 `FT-*`。

## 3. 机械门禁与验收边界

- `make domain-check`（可选 Tier 3 `ssot-lint ownership`）：校验 `docs/architecture/ownership.md` 登记的深模块闭集与 `Root` 列覆盖、模块页 `Carrier/Context/Capability/Runtime` metadata 与登记一致、必选三节结构（禁止手写 `### 路径前缀` 表）、共用运行载体模块页的 `owned` 声明、`## Seams` 4 列格式（内部 `consumes` 第 4 列必须为 `<peer>#<peer-seam>` 指针）与接缝级双向闭合，以及 L2 AC 到 Domain owner 的全量闭环。
- `make contract-check`（可选 Tier 3 `ssot-lint contract`）：校验契约唯一 `L3 module` 归属、`Seams` 元数据对 `<module>#<seam>` 的引用闭合、`UML classDiagram <<seam>>` 到 `FT-*` 的正向基线覆盖，以及 `US-NNNN/AC-XX` 验收账本全覆盖。
- 模块层序门禁（见[变更验证](../../implement/references/validation.md#gate-命令清单)，**实施阶段 `implement` 静态门禁**，不在 L3 设计阶段执行）：若消费仓库在 `Makefile`/CI 接入了层序检查，校验多模块共进程载体（按消费仓库 `AGENTS.md` 中的 carrier slug 分层约定）的一级子目录对齐 L3 module slug 或共享支撑层，且共享底层包零反向依赖模块包。仓库未接入时按 `NOT_RUN: 未接入 模块层序检查` 报告，不以其它检查冒充。
- 结构门禁通过只证明声明与图谱闭合；真实调用链组合与业务终态 readback 由 `implement` 的三层 Proof 实跑证明。
