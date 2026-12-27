---
name: to-contract
description: 把已接受的 L3 深模块、轻量合层档下的 L2 Story，或简单/旧项目 Contract-First 切片产出为 L4 Coding Design Contract（按需类图、状态图、时序图与 `FT/PBT` 账本）并完成校验。新增或修改 L4 设计、接口边界、状态机或验证账本时触发；gate 报错定位归 implement。
---

# To Contract

进入设计时使用[共享设计方法](../truth-mode/references/design-method.md)，从项目绑定找到当前事实和责任人；新增或修订本层 SSOT 时必须执行[跨层影响核查](../truth-mode/references/impact-audit.md)；正文表达遵守 [`unslop (writing)`](../unslop/references/writing.md)。

方法采用 synthesis-only 与 seam-first（参考 Matt Pocock `to-spec`）：本层通过按需 `UML classDiagram`（仅对外 `<<seam>>` 与边界概念）、`stateDiagram-v2` 与 `sequenceDiagram` 将业务意图编译为 `FT / PBT` 验证账本（全局跨载体 `E2E-NN` 唯一归属 `docs/architecture/system-overview.md`；跨进程协议字段归口源码原生协议定义如 `api/proto/` / OpenAPI；SQL 表列归口 `schema.sql` 等原生 schema）。

## Entry gate（按仓库档位自动适配，不强制上游全齐）

1. **独立 L3 架构档（仓库存在 `docs/architecture/ownership.md` 或 `modules/`）**：读取精确的 L2 `US-NNNN/AC-XX`（及 `EX-XX`）、L3 模块页（`## Seams`）与按需 `docs/domain/`。缺少上游锚点时返回对应 owner；历史讨论不替代当前锚点。
2. **轻量合层档（存在 `docs/user-story/`、无独立 L3）**：直接从已接受 L2 Story 进入本层；在 `## 1. 契约边界` 写清职责边界与不变量，`L3 module` 与 `Seams` 可省略，契约放 `docs/contracts/<slug>-contract.md` 或 `docs/contracts/<group>/<slug>-contract.md`。
3. **契约先行 / 绞杀者切片档（Contract-First：简单新仓或旧仓渐进收编，尚无 `docs/user-story/`）**：直接围绕明确需求或要改动的存量切片撰写独立黑盒契约（参见 [全场景渐进接入指南](../truth-mode/references/adoption.md)）；`US-NNNN/AC-XX` 锚点可暂缺（仍禁止虚构不存在的 `US/AC`），但必须声明至少 1 条 `FT/PBT`、`### 不变量与禁止漂移`、`Reject:` 与 `@covers(...)`。日后仓库建立 `docs/user-story/` 时自动升级为强 `US/AC` 闭合。

## 单 Owner 与 `1 : N` 聚合/状态机拆分原则

- **独立 L3 档**目录按 L3 module slug 组织（`docs/contracts/<module>/<slug>-contract.md`），每份契约头部绑定唯一 1 个 `L3 module`；**无独立 L3 档**直接放 `docs/contracts/<slug>-contract.md`。
- **按“一独立聚合 / 一正交状态机 / 一独立协议栈 = 1 份契约”拆分**：职责单一保持 `1 : 1`；无独立状态机的转发碎片并入所属子系统契约，不按单个 handler 拆碎。
- **合并判据**：同一事务边界、同一 canonical state 或共享状态闭集可共用一份契约；同进程/同部署单元/文件少不构成合并依据。每份契约的 `FT/PBT` 须可独立收集运行；跨契约引用写 `<slug>/FT-NN`，不重复书写同一规则。

## 三节极简契约结构（`Contract shape`）

1. **`## 1. 契约边界`**：
   - 元数据：`Contract slug`、`Non-goals`、`Implementation freedom`（独立 L3 档另必填唯一 `L3 module` 与 `Seams`；禁止手写 `Source packages` 与 `User Story acceptance`）。
   - **闭集边界与日志扩展分离**：业务状态、错误分类码与协议字段保持闭集；生产实现可在不改状态转移与外部判定的前提下向诊断日志追加排障字段。
   - **失败语义**：用户文案归 L2，领域归因与恢复归 L3，L4 仅拥有技术错误码、typed error 与传输映射。无结构化业务错误时不补造占位零值错误对象；细粒度业务错误不在透传或流式边界被重映射为粗粒度桶；错误一览仅可单源机械派生，已发布码值/序号固定不可漂移。
   - `### 不变量与禁止漂移`：非空，每条一句可判定的黑盒不变量（禁止写源码路径或 `Test*` 函数名字面量）。
2. **`## 2. 设计图`（按需准入的黑盒边界视图）**：
   - `### 类图`（按需 `classDiagram`）：只画对外 `<<seam>>` / `<<interface>>`、`<<enumeration>>` 与边界值对象，严禁画包内私有辅助 struct 或内部实现字段。
   - `### 状态图`（按需 `stateDiagram-v2`：仅满足跨事件持久化、同事件异态异果、非法转换显式拒绝时绘制）：独立中立 `ssot-lint contract` 拦截缺 `[*] -->` 初态、不可达状态、无非自环出边且未标 `--> [*]` 卡死状态、转移标签裸 `;` 与编号重复。
   - `### 时序图`（按需 `sequenceDiagram`：仅保留跨边界异步竞态、多步协作与故障恢复，含 `alt/critical`）：每个 `alt`/`critical` 分支须由 `FT` 认领。
   - 严禁包含 `### 存储模型` 子节或手抄物理列 `erDiagram`。
3. **`## 3. 验证账本`（`FT` / `PBT`）**：
   - 测试由测试源码中的 `@covers(<slug>/FT-NN)` / `@covers(<slug>/PBT-NN)` 反向认领；契约禁含物理 `Test` 列或 `### E2E` 子节（跨载体 `E2E-NN` 归 `system-overview.md`）。
   - `### FT` 表头 `| ID | Seam 与上游锚点 | 规则与防线 |`：规则列必填 `Reject: <被拦截的具体错误实现>`，不复述 `Given/When/Then` 步骤；每个 `<<seam>>` 类与 `alt`/`critical` 分支至少被 1 行 `FT` 点名。
   - `### PBT` 表头 `| ID | 不变量锚点 | ForAll | Hold |`：面向状态机、编解码、幂等与并发模块按需填写（四语言原生工具链与静态反假绿锚点读 [pbt-toolchains.md](references/pbt-toolchains.md)）。
   - **账本场景准入（防假想合成膨胀）**：按[场景推导与爆炸半径边界](../truth-mode/references/design-method.md#场景推导与爆炸半径边界)收敛 `FT` 与 `PBT`——`Reject:` 与 `ForAll` 生成域必须服从真实外部入口可达性与已接受上游不变量，常规模块遵循单故障预算（禁无契约依据的 `≥3` 重独立故障叠加或微秒级相邻系统调用间外部突变注入），不为低爆炸半径的不可达组合扩写契约防线。
   - 全仓 `docs/` 严禁出现源码路径字面量（含 `<path>:<line>`）与 `Test*` / `test_*` 测试函数名。

涉及高风险并发/异步协议（`.qnt`）或无界定理证明（`.lean`）时，单跳读取 [formal-methods.md](references/formal-methods.md)。

## 闭环与独立设计评审（`Design completion`）

- 仓库存在 `docs/user-story/` 时，账本至少锚定 1 个真实 `US-NNNN/AC-XX`，且每个被引用 `AC` 至少被 1 行非 `design_blocked` 的 `FT/PBT` 证明；对适用 `EX-*`，同行须含其所属 `US-NNNN/AC-NN`。
- 设计阶段严禁修改生产或测试代码，也严禁写空壳/无断言桩代码消除未认领警告（消费仓配了 `legacy_unclaimed_allowlist` 时按 [project.md](../truth-mode/references/project.md) 登记）。
- 机械检查通过后，按 [`code-review`](../code-review/SKILL.md) 派发 **1 次**独立高阶推理评审核查 L1–L4 语义承接、每条 `FT` 的 `Reject` 实效性、`PBT` 不变量强度及受影响面已有冻结测试冲突。发现直接上游缺陷时单级返回对应 owner（有独立 L3 回 [`to-architecture`](../to-architecture/SKILL.md)，无独立 L3 回 [`to-story`](../to-story/SKILL.md)）修复并重跑对应检查，不在 L4 放宽规则。
- 交付修订时同时产出变更图并控制规模，见 [`ship-workflow` SSOT MR](../ship-workflow/references/submit.md#ssot-mr改动-l1l4-设计文档)；通过 Human review 后交 [`to-plan`](../to-plan/SKILL.md)（或单 Unit 直入 [`implement`](../implement/SKILL.md)）。

## Validation

- 优先运行消费仓自有 `make contract-check`，或启用 Tier 3 独立中立 Linter：
  - `ssot-lint contract <contract paths>`（Contract MR 显式全检）
  - `ssot-lint contract --all`（全量审计） / `--against <base>`（增量受影响范围）
- 触及 `.qnt` / `.lean` 或其 `@sources` 等绑定面时按 [formal-methods.md](references/formal-methods.md) 与[变更验证](../implement/references/validation.md#gate-命令清单)运行对应形式化检查；未接入的门禁报 `NOT_RUN`。详细规则见 [seam-wiring.md](../truth-mode/references/seam-wiring.md)。

## Template

- [L4 Coding Design Contract](templates/l4-contract/template.md)
