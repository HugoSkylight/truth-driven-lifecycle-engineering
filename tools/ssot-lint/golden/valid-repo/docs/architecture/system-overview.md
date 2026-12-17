# System Overview

## 架构能力闭集

| Stable capability | 架构能力 | 责任 | 不拥有 |
|---|---|---|---|
| protocol-translation | Protocol Translation | 外部协议转译 | 订单领域规则 |

## 生产执行拓扑闭集

| Stable execution | Kind | 生命周期关系 | 当前职责 | 不拥有 |
|---|---|---|---|---|
| primary-runtime | resident-process | host | 入口组装与协议转译 | 订单领域规则 |
