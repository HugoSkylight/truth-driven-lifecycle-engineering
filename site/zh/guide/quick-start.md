---
title: 3 分钟快速上手（Contract-First 与反假绿闭环）
description: 免 Go/Node 一键安装 TDLE（ssotctl 与 ssot-lint），在任意新项目或存量老仓中 3 分钟跑通档 B Contract-First 与机械反假绿闭环。
---

# 3 分钟快速上手

接入 **TDLE** 无需提前铺设整套架构手册，也无需在本机安装 Go 或 Node 编译环境。任意新项目或存量老仓都可以在 3 分钟内通过**档 B（Contract-First）**跑通机械反假绿闭环。

## 如何安装 TDLE？

面向 **macOS、Linux、Windows（`amd64` / `arm64`）** 的预编译静态二进制发布在 [GitHub Releases](https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest) 并强制校验 `SHA256SUMS`。

### 方式一：一键脚本安装（推荐）

**macOS & Linux：**
```bash
curl -fsSL https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.sh | sh

cd /path/to/your-project
ssotctl init
```

**Windows PowerShell：**
```powershell
irm https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.ps1 | iex

cd C:\path\to\your-project
ssotctl init
```

### 方式二：编码宿主插件市场

- **Claude Code**：
  ```bash
  claude plugin marketplace add "https://github.com/HugoSkylight/truth-driven-lifecycle-engineering.git#main"
  claude plugin install tdle@tdle-marketplace
  ```
- **OpenAI Codex**：
  ```bash
  codex plugin marketplace add https://github.com/HugoSkylight/truth-driven-lifecycle-engineering.git --ref main
  codex plugin add tdle@tdle-marketplace
  ```

## Contract-First 反假绿闭环怎么跑？

### 1. 声明 1 份黑盒 L4 契约（`docs/contracts/order-core-contract.md`）

声明不变量、公共接缝与 `Reject:` 失败防线（`ssot-lint` 同时原生支持中文与英文规范标题）：

````markdown
# Order Core L4 Contract

## 1. 契约边界
- **Contract slug**: `order-core`
- **Non-goals**: 不包含传输层协议解析。
- **Implementation freedom**: 内部账本数据结构与单号生成算法自由。

### 不变量与禁止漂移
- `INV-01`: 已创建订单的金额必须严格大于零，非正金额输入不得写入账本。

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
| `FT-01` | `OrderService` | 正金额请求创建订单并读回一致金额。Reject: 返回零金额或未落账 |
| `FT-02` | `OrderService` | 零或负金额请求显式报错且不落账。Reject: 静默接受非正金额 |

### PBT
| ID | 不变量锚点 | ForAll | Hold |
|---|---|---|---|
| `PBT-01` | `INV-01` | 任意整数金额 `amount <= 0` | `OrderService.create(amount)` 始终拒绝且账本长度不变 |
````

### 2. 在真实测试中用 `@covers(...)` 反向认领（`tests/test_orders.py`）

```python
from hypothesis import given, strategies as st
from src.orders import OrderService

# @covers(order-core/FT-01)
def test_create_order_persists_positive_amount():
    svc = OrderService()
    order = svc.create(100)
    assert order["amount"] == 100
    assert len(svc.orders) == 1

# @covers(order-core/PBT-01)
@given(amount=st.integers(max_value=0))
def test_non_positive_amounts_never_persist(amount: int):
    svc = OrderService()
    try:
        svc.create(amount)
        raised = False
    except ValueError:
        raised = True
    assert raised is True
    assert len(svc.orders) == 0
```

### 3. 机械验真（拦截空壳测试与漏认领）

```bash
ssot-lint readiness --verify-implementation docs/contracts/order-core-contract.md
```

一旦 Agent 漏认领 `FT-02`、写出无断言空函数（`def test_ft02(): pass`）、无条件跳过，或在没有原生属性测试生成器（`@given` / `rapid` / `fc.assert` / `proptest!`）的情况下冒充 PBT，`ssot-lint` 直接以退出码 `1` 阻断。
