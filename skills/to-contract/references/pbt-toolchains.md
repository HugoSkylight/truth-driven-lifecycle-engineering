# `PBT-*` 四语言同构原生工具链与静态反假绿规范

凡契约包含 `stateDiagram-v2` 状态机，或涉及状态机不变量、幂等性、代际单调性、编解码/投影往返时，按四语言唯一指定原生库（同源 Conjecture 自动 Shrinking 架构）登记与实现 `PBT-*`：

| 语言栈 | 唯一采用工具 | 依赖位置 | 标准写法与状态机 API | `ssot-lint readiness --verify-implementation` 静态反假绿锚点（可选 Tier 3） |
|---|---|---|---|---|
| **Go** | `pgregory.net/rapid` | 各模块 `go.mod`（零外部传递依赖） | `rapid.Check(t, ...)`、`rapid.Repeat(...)` / `rapid.StateMachine`；状态机可用仓库共享的 `statemachine` 测试辅助包提供的 `Check` / `Run` / `ReplayITF` | 静态校验函数体非空且包含 `rapid.Check`、`rapid.Repeat` 或 `statemachine.Check` / `Run` / `ReplayITF` |
| **Python** | `hypothesis` | 对应服务的 `pyproject.toml` 开发依赖组（如 `[dependency-groups].dev`） | `@given(...)`、`RuleBasedStateMachine` (`@rule`, `@invariant`, `@precondition`) | AST 校验含 `@given` 装饰器或 `RuleBasedStateMachine` 子类/TestCase |
| **TypeScript** | `fast-check` | 对应前端或 Web 控制台包的 `package.json` `devDependencies`（零外部传递依赖） | `fc.assert(fc.property(...))`、`fc.commands` + `fc.modelRun` / `fc.asyncModelRun` | 静态校验函数体包含 `fc.assert`、`fc.modelRun` 或 `fc.asyncModelRun` |
| **Rust** | `proptest` | 对应 crate 的 `Cargo.toml` `[dev-dependencies]` | `proptest! { ... }`、`proptest_state_machine` | 静态校验包含 `proptest!` 或 `proptest_state_machine` |
