# L3 Domain 模板

用于 L3 `docs/domain/README.md`（Subdomain + Context Map）与
`docs/domain/<context>.md`（Bounded Context 详页）。本模板由
[四层事实模型](../../../truth-mode/references/governance-whitepaper.md) 治理。

当前模型中，User Journey 拥有业务流程图与决策点，User Story 拥有可验收的
`US-NNNN/AC-XX`；Domain 负责回答哪个 Bounded Context 承载并裁决这些语义，哪些身份、
生命周期、不变量与决策必须在同一语言边界内保持一致。

## 行业基线

- Eric Evans 的 *Domain-Driven Design*：Subdomain、Bounded Context、Ubiquitous
  Language、Context Map 与模型边界。
- Vaughn Vernon 的 *Implementing Domain-Driven Design* 与
  *Domain-Driven Design Distilled*：战略设计、Context 协作与 Aggregate 判定。
- DDD Context Mapping 模式：Customer/Supplier、Published Language、
  Anti-Corruption Layer、Separate Ways 等上下文关系。

这些是业界广泛采用的设计原则与模式，不是一套可机械认证的单一正式标准。本模板在其
基础上增加四层 SSOT 的单向依赖、事实所有权和反向追溯约束。

## 推导顺序

没有既有 Domain 锚点的新增需求从 `docs/MISSION.md` 开始,再按相关 Outcome → User
Journey（流程图与决策点）→ User Story（Path/Rule 与 AC）→ 当前 Domain 自顶向下推导。
候选边界确定后才读取 Architecture/L4,只校验承载关系、契约和实现缺口。

修改已有 Domain 时从当前 `docs/domain/README.md` 与 Context 详页开始,只读取相关 L2
Journey 节点与 User Story AC。能证明 L2 语义与约束不变就停止,不读取 Mission;L2 缺失、
冲突或必须变化时暂停 L3,进入 L2 amendment。

先识别 Subdomain，再定义 Bounded Context。服务、代码目录、API、数据库、消息通道、
部署单元和厂商产品不能参与第一轮 Context 命名。User Journey 展示跨角色的业务路径，
也不得机械地一条 Journey 建一个 Context。

## 本目录内的事实真源

- `docs/domain/README.md` 拥有 Subdomain 分类和 Context 关系。
- Context 详页拥有各自的所有权、统一语言、模型、不变量和 `US-NNNN/AC-XX` 承载。
- README 的 Context 总表和 Mermaid 是派生索引，不得引入独立事实；AC 到 Context 的所有权只在 Context 详页。

## Context Map 骨架（`docs/domain/README.md`）

````markdown
# <产品> L3 领域模型

## 领域范围与边界

- **覆盖**：<当前领域模型覆盖的业务能力>。
- **不覆盖**：<由外部 Context 或相邻产品拥有的责任>。
- **主要边界**：<必须保持的语言、身份、生命周期、不变量与决策所有权边界>。

## Subdomain

| Subdomain | 类别 | 要解决的业务问题 | Bounded Context |
|---|---|---|---|
| <业务能力> | Core / Supporting / Generic | <业务问题> | [<Context>](<context>.md) |

## Context 关系矩阵

| Context A | Context B | 方向 | 关系模式 | 集成或翻译模式 | 最小交互语义 | 翻译责任 |
|---|---|---|---|---|---|---|
| <Context A> | <Context B> | A Upstream → B Downstream / B Upstream → A Downstream / Peer | Customer/Supplier / Partnership / Conformist / Shared Kernel / Separate Ways | Open Host Service / Published Language / ACL / 无集成 | <交换的最小事实；Separate Ways 时填“无”> | <由谁翻译什么；无集成时填“无”> |

## Context Map（派生视图）

```mermaid
graph TB
    subgraph Core["核心域 Core"]
        A["<Context A><br/><业务职责>"]
    end
    subgraph Supporting["支撑域 Supporting"]
        B["<Context B><br/><业务职责>"]
    end
    subgraph External["外部 Context"]
        C["<External Context><br/><外部责任>"]
    end
    A -->|"<最小业务事实>"| B
    B -->|"<Published Language / ACL>"| C
```

## Bounded Context 总表（派生索引）

| Bounded Context | 对齐的 Subdomain / 外部边界 | 拥有的业务事实与决策 | 明确不拥有 |
|---|---|---|---|
| <Context> | <Subdomain> | <facts / decisions> | <non-ownership> |
| <External Context> | External：<外部边界> | <外部拥有的最小事实> | <本产品的事实> |

## 关键边界裁决

- **<概念 A> 不等于 <概念 B>**：<身份、生命周期、不变量、决策所有权与翻译边界>。

````

## Bounded Context 详页骨架（`docs/domain/<context>.md`）

```markdown
# <领域中文名> <English Context> Context

所属：**内部 Subdomain `<Subdomain>` / External Context `<外部边界>`**（二选一；内部
Subdomain 的分类见总表）。

## Context 使命

<本 Context 为哪个角色解决什么业务问题，并拥有何种业务决策。>

## 所有权边界

本 Context 拥有：

- <具有明确身份、生命周期、不变量或决策责任的业务事实>。

本 Context 不拥有：

- <相邻 Context 或外部上下文的事实；说明消费或翻译责任>。

## 本地业务规则与状态

| L2 验收 | 本地承载说明 |
|---|---|
| `US-NNNN/AC-XX` | <承载该验收的领域模型与 `INV-NN` 编号> |

每一行恰一个 `US-NNNN/AC-XX`（反引号包裹），说明非空，填写承载该 AC 的领域模型与 `INV-NN` 编号。全仓每个 AC 恰有一个 Domain Owner
（`make domain-check` 全量闭环强制）。

## 统一语言

| 术语 | 本 Context 含义 | 边界 |
|---|---|---|
| <Term> | <本地业务含义> | <与相邻概念的边界> |

## 已确认领域模型

<只写由身份、生命周期或不变量证明的模型。没有 Aggregate 时明确说明原因，不要硬凑。>

### Aggregate

- **<Aggregate>**：<身份、生命周期和必须立即保持的不变量>。

### 其他模型

- **<Value Object / Entity / Domain Policy>**：<为什么需要该模型>。

## 不变量

- `INV-01`：<任何用例都不能违反的一条业务规则>。
- `INV-02`：<另一条互不依赖的领域不变量；一条只写一条规则，不用分号并列>。

## 领域事实

- **<过去式业务事实>**：<对跨 Context 协作有何意义>。

```

## 权威规则与门禁

- Subdomain 分类、Bounded Context 边界、原子不变量编号（`INV-NN`）、`US-NNNN/AC-XX` 唯一 Domain Owner 闭环及增量卫生门禁，统一以 [`to-architecture` `SKILL.md`](../../SKILL.md) 与[稳定 ID 契约](../../../truth-mode/references/stable-id-contract.md)为准，本模板不重复维护规则清单。
- 若项目接入 Tier 3 独立契约 Linter，可运行 `ssot-lint ownership`（或消费仓 `make domain-check`）；产品代码根与归属豁免的仓库差异按需写在可选的 `.ssot-lint.json`（兼容旧 `docs/.ssot.json` 只读；`product_roots`、`non_production_roots`、`unowned_exempt_roots`、`unowned_pending`），字段定义见[项目绑定](../../../truth-mode/references/project.md)。未接入时由评审与源码核对。
