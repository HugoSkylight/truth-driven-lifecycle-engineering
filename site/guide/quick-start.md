---
title: 3-Minute Quick Start (Contract-First & Anti-Fake-Green)
description: Install TDLE (ssotctl and ssot-lint) in seconds and run a standalone Tier B Contract-First anti-fake-green check in any new or legacy repository.
---

# 3-Minute Quick Start

**TDLE** requires zero upfront architecture manuals and zero Go or Node toolchains to install. You can adopt it on any existing or greenfield repository in under three minutes using **Tier B (Contract-First)**.

## How do I install TDLE?

Prebuilt static binaries for **macOS, Linux, and Windows (`amd64` & `arm64`)** are published on [GitHub Releases](https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest) and verified against `SHA256SUMS`.

### Option 1: One-Line Binary Installer (Recommended)

**macOS & Linux:**
```bash
curl -fsSL https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.sh | sh

cd /path/to/your-project
ssotctl init
```

**Windows PowerShell:**
```powershell
irm https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.ps1 | iex

cd C:\path\to\your-project
ssotctl init
```

### Option 2: Host Plugin Marketplaces

- **Claude Code**:
  ```bash
  claude plugin marketplace add "https://github.com/HugoSkylight/truth-driven-lifecycle-engineering.git#main"
  claude plugin install tdle@tdle-marketplace
  ```
- **OpenAI Codex**:
  ```bash
  codex plugin marketplace add https://github.com/HugoSkylight/truth-driven-lifecycle-engineering.git --ref main
  codex plugin add tdle@tdle-marketplace
  ```

## How does the Contract-First anti-fake-green loop work?

### 1. Define a black-box L4 contract (`docs/contracts/order-core-contract.md`)

Declare invariants, public seams, and explicit `Reject:` failure candidates. Both English and Chinese canonical headings are natively supported by `ssot-lint`.

````markdown
# Order Core L4 Contract

## 1. Contract Boundary
- **Contract slug**: `order-core`
- **Non-goals**: Transport protocol parsing.
- **Implementation freedom**: Internal storage structure and ID generation.

### Invariants & Non-Negotiables
- `INV-01`: Persisted order amounts must be strictly positive; non-positive inputs must never mutate state.

## 2. Design Diagrams
### Class Diagram
```mermaid
classDiagram
    class OrderService {
        <<seam>>
        +create(amount int) Order
    }
```

## 3. Verification Ledger
### FT
| ID | Seam & Upstream Anchors | Rules & Rejects |
|---|---|---|
| `FT-01` | `OrderService` | Positive amount creates an order and reads back the exact amount. Reject: returns zero amount or drops write |
| `FT-02` | `OrderService` | Zero or negative amount raises an error without mutating state. Reject: silently accepts non-positive amount |

### PBT
| ID | Invariant Anchor | ForAll | Hold |
|---|---|---|---|
| `PBT-01` | `INV-01` | Any integer `amount <= 0` | `OrderService.create(amount)` rejects and ledger length stays unchanged |
````

### 2. Claim ledger rows from real tests (`tests/test_orders.py`)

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

### 3. Verify closure mechanically

```bash
ssot-lint readiness --verify-implementation docs/contracts/order-core-contract.md
```

If an agent leaves `FT-02` unclaimed, points `@covers(...)` to a non-existent ID, writes an assertion-free test (`def test_ft02(): pass`), or claims `PBT-01` without a native property generator (`@given` / `rapid` / `fc.assert` / `proptest!`), `ssot-lint` exits `1` with an exact rule violation.
