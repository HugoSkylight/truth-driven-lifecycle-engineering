# L3 Module Architecture 模板

用于 `docs/architecture/modules/<carrier>.md`。文件名与 Carrier 必须一致。

```markdown
# <Carrier display name>

- **Carrier**: `<carrier>`
- **Context**: `<单个 domain slug 或单个连字符>`
- **Capability**: `<单个 architecture capability slug 或单个连字符>`
- **Runtime**: `<ownership.md runtime>`

一个 carrier 至多 1 个 Context、至多 1 个 Capability；承载多个 Context 或多个 Capability 的事实时必须拆成多个 carrier。组合根的 Context 为 `-`。

## Ownership

- **Owns**: <唯一拥有的模块语义>。
- **Does not own**: <相邻 owner 的事实与终态>。

## Module architecture

<逻辑组件、职责和依赖方向；不写实现状态。>

聚合依据：<本 carrier 内组件共享的 canonical state、不变量或同一设计决策；只写事实，不写过程。>

<仅当多个 carrier 共用本 Runtime 时保留下表，单模块载体删除此表。>

| 归属 | 代码目录 |
|---|---|
| owned | `<Root>/<本模块领域包目录>/**` |

## Seams

| Direction | Peer carrier | Seam | Value / Fact |
|---|---|---|---|
| consumes | `<peer>` | `consume-<peer>` | `<peer>#<peer-seam>` |
| produces | `<peer>` | `publish-<peer>` | <一句话写本模块交出的领域事实（单源定义）> |
| consumes | external:<name> | `consume-external-<name>` | <一句话写外部系统交来的领域事实（单源定义）> |
```

## 权威规则与检视

- 模块页 metadata、Carrier 基数与聚合判据、4 列 `## Seams` 双向对等闭合及深模块检视标准，统一以 [`to-architecture` `SKILL.md`](../../SKILL.md)（含 [`Module design quality`](../../SKILL.md#module-design-quality)）为准；物理目录归属由 `docs/architecture/ownership.md` 的 `Root` 列派生；多个 carrier 共用一个 Runtime 时，以各模块页 `## Module architecture` 末尾的 `owned` 行为准，写法见 [`Module architecture contract`](../../SKILL.md#module-architecture-contract)。`owned` 行只写 `<Root>` 起头的目录根，不写子包级前缀表。
- 若项目接入 Tier 3 独立契约 Linter，可运行 `ssot-lint ownership`（或消费仓 `make domain-check`）；未接入时由模块设计质量检查与独立评审把关。
