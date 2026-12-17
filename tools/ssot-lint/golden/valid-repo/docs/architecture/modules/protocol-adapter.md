# Protocol Adapter

- **Carrier**: `protocol-adapter`
- **Context**: -
- **Capability**: `protocol-translation`
- **Runtime**: `primary-runtime`

## Ownership

- **Owns**: 外部请求解析与转发。
- **Does not own**: 订单金额规则与落账状态。

## Module architecture

接收外部请求并投递给订单执行模块。

## Seams

| Direction | Peer carrier | Seam | Value / Fact |
|---|---|---|---|
| produces | `order-runtime` | publish-order | 已解析的订单创建请求 |
