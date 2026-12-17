# Order Runtime

- **Carrier**: `order-runtime`
- **Context**: `order-management`
- **Capability**: -
- **Runtime**: `worker-runtime`

## Ownership

- **Owns**: 订单创建、金额校验与账本状态。
- **Does not own**: 外部传输协议解析。

## Module architecture

通过 OrderService 校验金额并写入订单。

## Seams

| Direction | Peer carrier | Seam | Value / Fact |
|---|---|---|---|
| consumes | `protocol-adapter` | consume-order | `protocol-adapter#publish-order` |
