# 分层 CI 护栏配方（Zero-Coupling CI Guardrails）

核心原则：**TDLE 适配仓库，仓库不对 TDLE 插件产生任何强依赖。**
接入 TDLE 的业务仓库不应在 `AGENTS.md` 或项目 skill 中硬编码 TDLE 插件名/内部 skill 名，不应要求安装 TDLE 才能开发或通过 CI，也不应维护 TDLE 私有配置（如 `docs/.ssot.json`）。

TDLE 扮演「CI 脚手架教练」角色：按项目当前成熟度，引导团队选型并把护栏**一次性固化进项目自有 CI 与测试套件**；建完后即使卸载 TDLE 插件，项目 CI 仍 100% 独立运行。

## 四档渐进 CI 护栏配方

| 档位 | 适用阶段 | 推荐固化的标准工具 / 项目自有检查 | 依赖 TDLE 插件？ |
| :--- | :--- | :--- | :--- |
| **Tier 0 · 基础护栏** | 所有新/旧仓库 | 编译器与类型检查、格式化、语言原生 Linter（Go `golangci-lint` · Rust `clippy` · TS `oxlint`/`eslint` · Python `ruff`）、单元测试 | 否 |
| **Tier 1 · 质量与架构护栏** | 持续演进的中型仓库 | 增量复杂度/重复率（`lizard` / `jscpd`）、依赖方向守卫（Go `depguard` 或 `go/packages` 单测 · TS `dependency-cruiser` · Rust Cargo crate 边界 · Python `import-linter` · 跨语言 `ast-grep`）、接口破坏性检查（`buf breaking` / `oasdiff`）、前端 `DESIGN.md` 对齐（`stylelint` + 前端包内同目录 token 单测） | 否 |
| **Tier 2 · 高危防线** | 涉及安全、并发、状态机、恢复逻辑 | 增量覆盖率门槛 + 增量变异测试（Go `mutator` · Rust `cargo-mutants` · TS `stryker` · Python `mutmut`）；静态空壳/无断言测试规则（`ast-grep` 或原生 lint，与变异测试互补） | 否 |
| **Tier 3 · 契约与归属闭合** | 显式采用多份 L4 Contract 与 L3 `ownership.md` 的重度仓库 | 独立于 TDLE 插件的中立开源 Linter **`ssot-lint`**（仅聚焦 `contract/@covers`、`readiness`、`ownership`、`ac-titles`、`weak-tests`，零插件依赖，附公开 Verification Spec 与 Golden 一致性测试夹具）；或按同一套 Golden 夹具实现项目自有检查器 | 否 |

## 落地守则

1. **标准工具优先**：复杂度、重复率、静态 lint、依赖边界、接口 breaking、样式红线一律交业界标准工具，不为通用工程问题自研解析器。
2. **前端 `DESIGN.md` 归前端原生测试**：把 `DESIGN.md` ↔ CSS `:root` 变量对齐、4px 网格与 WCAG 4.5:1 对比度检查写成前端包内同目录单元测试（随 `pnpm test` / `vitest` 运行），并用 `stylelint` 拦截原始色值与渐变，消除跨仓配置文件。
3. **新增或加严门禁必须双证**：任何固化进 CI 的检查（含自定义 `ast-grep` 规则或项目校验脚本）必须同时附带**至少 1 个合法正例（必 pass）与 1 个非法反例（必 fail）**的自动化测试，防止门禁静默失效或被顺手放宽转绿。
4. **不在 CI 强卡低 ROI 排版**：Markdown 措辞、章节润色、四层图谱可视化与 Plan DAG 编排留在设计/评审会话阶段，不作为刚性 CI 阻断器。
5. **非推导业务知识归项目自有配置**：如果项目有无法从目录自动推导的业务映射或历史债务账本（如少量历史未认领 `FT` 白名单、自定义服务映射），显式保存在项目自有中立配置（如 `.ssot-lint.json` 或项目 `tools/ci/` 清单）中并受评审保护，删旧配置时不得退化为静默放行。
