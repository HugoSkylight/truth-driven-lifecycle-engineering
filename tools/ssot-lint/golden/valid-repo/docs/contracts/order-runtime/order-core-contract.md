# Order Core L4 Contract

## 1. 契约边界

- **Contract slug**: `order-core`
- **L3 module**: `order-runtime`
- **Seams**: `order-runtime#consume-order`
- **Non-goals**: 不实现 `protocol-adapter` 传输协议解析。
- **Implementation freedom**: 内部账本存储结构与编号生成算法自由。

### 不变量与禁止漂移

- 已创建订单的金额必须严格大于零，非正金额不得写入账本。
- 不得修改、删除、跳过或弱化本契约账本登记的测试。

## 2. 设计图

### 类图

```mermaid
classDiagram
    class OrderService {
        <<seam>>
        +create(amount int) Order
    }
```

## 3. 验证账本

### FT

| ID | Seam 与上游锚点 | 规则与防线 |
|---|---|---|
| `FT-01` | `OrderService`; `order-runtime#consume-order`; `US-0001/AC-01〔创建订单〕`; `US-0001/EX-01〔创建订单〕` | 正金额请求创建订单并读回一致金额。Reject: 返回零金额或未落账 |
| `FT-02` | `OrderService`; `order-runtime#consume-order`; `US-0001/AC-02〔拒绝非法金额〕`; `US-0001/EX-02〔拒绝非法金额〕` | 零或负金额请求被显式拒绝且不落账。Reject: 静默接受非正金额 |

### PBT

| ID | 不变量锚点 | ForAll | Hold |
|---|---|---|---|
| `PBT-01` | `INV-01`; `US-0001/AC-02〔拒绝非法金额〕` | 任意整数金额 `amount <= 0` | `OrderService.create(amount)` 始终拒绝且账本长度不变 |
