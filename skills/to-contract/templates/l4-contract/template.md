# L4 Contract 模板

用于 `docs/contracts/<module>/<contract-slug>-contract.md`（独立 L3 架构档）或 `docs/contracts/<contract-slug>-contract.md`（轻量合层档，省略 `L3 module` 与 `Seams`）。独立 L3 档下每份契约向上唯一归属 1 个 L3 模块；复合模块按“一独立聚合 / 一正交状态机 / 一独立协议栈 = 1 份契约”拆分。Contract 只保留语言无关、目录无关的黑盒边界规格；协议字段唯一归口源码原生协议定义（如 `api/proto/` 与 OpenAPI），SQL 表列唯一归口 `schema.sql` 等原生 schema。

````markdown
# <Name> L4 Contract

## 1. 契约边界

- **Contract slug**: `<contract-slug>`
- **L3 module**: `<module>`
- **Seams**: `<module>#<seam>`
- **Non-goals**: <相邻 owner 契约 slug/模块名及排除的表面>。
- **Implementation freedom**: <内部包划分、私有数据结构、存储表列与重试节奏>。

### 不变量与禁止漂移

- <每条一句可判定的黑盒边界或领域不变量；不写编号，不写源码路径或 `Test*` 函数名>。
- 不得修改、删除、跳过或弱化本契约账本登记的测试。

## 2. 设计图

### 类图
按需：仅声明对外 `<<seam>>` 接口、枚举闭集与公开边界概念值对象；严禁画内部私有结构体，无需声明时删除本小节。
```mermaid
classDiagram
    class <SeamInterface> {
        <<seam>>
        +<Method>(<Input>) <Output>, error
    }
```

### 状态图
仅在同时满足「跨事件持久化、同事件异态异果、非法转换显式拒绝」三条件时编写；否则删除本小节。
```mermaid
stateDiagram-v2
    [*] --> <StateA>
    <StateA> --> <StateB>: <Event>
    <StateB> --> [*]
```

### 时序图
仅在跨边界异步竞态、多步跨接缝协作或故障恢复场景编写（每个 `alt`/`critical` 分支对应一行 FT）；否则删除本小节。
```mermaid
sequenceDiagram
    participant C as <Caller>
    participant S as <SeamInterface>
    C->>S: <Method>(<Input>)
    alt <分支标签>
        S-->>C: <Rejected>
    else 主路径
        S-->>C: <Output>
    end
```

## 3. 验证账本

测试落点由测试源码 `@covers(<slug>/FT-NN)` / `@covers(<slug>/PBT-NN)` 单向认领；跨载体 `E2E-NN` 唯一归属 `docs/architecture/system-overview.md`。

### FT
| ID | Seam 与上游锚点 | 规则与防线 |
|---|---|---|
| `FT-01` | `<SeamInterface>`; `<module>#<seam>`; `US-NNNN/AC-02` | <一句可判定的契约规则>。Reject: <被拦截的具体错误实现> |

### PBT
| ID | 不变量锚点 | ForAll | Hold |
|---|---|---|---|
````

## 权威规则与门禁

- 规则以 [`to-contract` `SKILL.md`](../../SKILL.md) 与[项目绑定](../../../truth-mode/references/project.md)为准；若项目接入了 Tier 3 独立契约 Linter，可运行 `ssot-lint contract --against <base>` 与 `ssot-lint ac-titles --against <base>`（或消费仓等价 `make contract-check` / `make ac-title-check`；Contract MR 显式传 `<paths>` 全检契约结构与全仓孤儿 AC / 切片覆盖）。未接入时按契约核对清单与语义评审把关。
