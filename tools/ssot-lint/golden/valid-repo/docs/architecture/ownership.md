# Ownership Registry

## 运行载体闭集

| runtime | Root | 含义 |
|---|---|---|
| primary-runtime | `src/primary` | 协议适配载体 |
| worker-runtime | `src/worker` | 订单执行载体 |

## 存储组件闭集

| Component | Namespace syntax | 含义 |
|---|---|---|
| document-store | document-store:<prefix>* | 订单文档存储 |

## 承载登记表

| Carrier | Context | Capability | Runtime | Backing Components | External Providers |
|---|---|---|---|---|---|
| protocol-adapter | - | protocol-translation | primary-runtime | none | none |
| order-runtime | order-management | - | worker-runtime | none | none |

## 生产组合根闭集

| Process | Composition Root Carrier | Runtime | Kind | 组装责任 | 负边界 |
|---|---|---|---|---|---|
| primary-runtime | protocol-adapter | primary-runtime | pure | 入口组装 | 订单领域规则 |
