# SSOT Contract Verification Specification (`ssot-lint/v1`)

本规范以工具无关、插件无关的方式定义分层契约仓库的五组机械验证契约与配置格式。任何语言的实现（包括参考实现 `tools/ssot-lint/` 或项目自有 CI 脚本）均应通过 `tools/ssot-lint/golden/` 中的可执行 Golden Conformance Fixtures。

## 1. 退出码与 JSON 输出契约

| 退出码 | 语义 |
|---|---|
| `0` | 检查通过（零违规） |
| `1` | 发现至少一条规范违规 |
| `2` | 用法错误、非法配置、缺失基线或运行时依赖不可用（`NOT_RUN`） |

启用 `--json` 时（除 `scan weak-tests` 固定输出 TSV 外），标准输出输出单行 JSON，遵循 `ssot-lint/v1` schema：

```json
{
  "schema": "ssot-lint/v1",
  "command": "contract | readiness | ownership | ac-titles | version",
  "ok": true,
  "violations": [
    { "rule": "<rule-code>", "file": "<optional-rel-path>", "line": 0, "msg": "<human-readable>" }
  ],
  "not_run": ["<optional-reason>"],
  "error": "<optional-fatal-error>"
}
```

## 2. 零配置默认与可选 `.ssot-lint.json`

检查器必须支持**零配置运行**（内置默认 `product_roots`、`source_roots`、`scan_roots`、`shared_prefixes`）。

配置文件解析优先级：
1. 仓库根目录 `.ssot-lint.json`（推荐中立路径）；
2. 若上述文件不存在，只读回退 `docs/.ssot.json`（兼容存量仓库，静默忽略已退役键如 `design_surfaces`、`gitlab_issue_status_labels`）；
3. 均不存在则使用内置默认值。

合法可选字段：

| 字段 | 类型 | 语义 |
|---|---|---|
| `product_roots` | `string[]` | 纳入生产归属检查的源码根目录前缀（归一化为尾斜杠） |
| `non_production_roots` | `string[]` | 从生产归属检查排除的非生产目录 |
| `unowned_exempt_roots` | `Record<string, string>` | 经显式理由豁免归属的目录及原因 |
| `unowned_pending` | `Record<string, string>` | 存量待裁决债务清单；无匹配未归属文件时须报 stale |
| `source_roots` | `string[]` | 生产符号索引扫描根 |
| `parsed_anchor_markers` | `string[]` | 额外允许的自定义锚点标记 |
| `scan_roots` | `string[]` | `@covers(...)` 测试认领扫描根 |
| `shared_prefixes` | `string[]` | 共享底座 glob 前缀（不归属单一模块） |
| `e2e_proto_service_map` | `Record<string, string>` | 跨进程 E2E 协议服务名到运行载体映射 |
| `e2e_runtime_peer_patterns` | `Record<string, string>` | 运行载体调用对端的正则特征 |
| `e2e_harness_runtimes` | `string[]` | 仅作 E2E 驱动器的非业务载体名 |
| `legacy_contract_root` | `string` | 历史基线契约目录迁移映射（须位于 `docs/` 下且在 `docs/contracts` 外） |
| `legacy_unclaimed_allowlist` | `string[]` | 已接受但尚未实现的存量 `<slug>/(FT|PBT)-NN` 豁免清单 |

## 3. 五组机械校验规则

### 3.1 `contract` — L4 契约结构、作用域与 `@covers` 闭环

- **结构与边界（`contract.design`）**：每份 `docs/contracts/<module>/<slug>-contract.md` 具备唯一 `Contract slug`、有效 `L3 module` 与 `Seams` 声明（轻量合层契约可省略 `L3 module` / `Seams`）；类图 `<<seam>>` 至少被一行正向 `FT-*` 点名；`FT-*` 含可执行规则与 `Reject:` 防线；`PBT-*` 含非空 `ForAll` 与 `Hold`。
- **上游覆盖（`contract.orphan_acceptance` / `contract.slice_coverage`）**：`docs/user-story/` 中每个 `US-NNNN/AC-XX` 须由至少一条有效 `FT/PBT` 覆盖，无孤儿 AC。
- **`@covers` 双向闭合（`contract.covers_closure` / `contract.landing`）**：
  - 源码注释 `@covers(<slug>/(FT|PBT)-NN)` 与 `@covers(E2E-NN)` 必须指向真实存在的契约账本条目，禁止悬空引用；
  - 被 `@covers` 认领的测试符号必须解析为真实测试函数且非空壳/无断言/永真占位。
- **增量作用域（`--against <base>`，`contract.scope`）**：自动根据 `<base>...HEAD` 中改动的契约、源码与测试计算受影响契约集合；禁止删除基线 `<<seam>>`、检查 ID、不变量条目或清空 `PBT Hold`。

### 3.2 `readiness` — 显式契约实施就绪度

- 校验目标契约文档可解析，且 `--check <ID>` 仅引用存在的 `FT-*` / `PBT-*`（`readiness.unknown_check`）。
- 传入 `--verify-implementation` 时（`readiness.implementation`）：
  - 所选每条 `FT-*` / `PBT-*` 必须有至少一个有效 `@covers(...)` 认领；
  - 对应测试函数必须为非空壳真实断言；
  - `PBT-*` 认领测试必须静态命中对应语言的属性测试框架锚点（Go `rapid`、Python `hypothesis` `@given`/`RuleBasedStateMachine`、TS/JS `fast-check` `fc.assert`/`fc.modelRun`、Rust `proptest!`）。

### 3.3 `ownership`（别名 `domain` / `architecture`）— L3 归属与接缝闭合

- **全量架构校验**：
  - `docs/architecture/ownership.md` 登记的运行载体、承载登记表与 `docs/architecture/modules/<carrier>.md` 一一闭合；
  - 模块页 `## Seams` 4 列对等表（`Direction | Peer carrier | Seam | Value / Fact`）满足双向闭合：内部 `consumes` 第 4 列必须是 `<peer>#<peer-seam>` 指针且对端存在对应 `produces` 行；
  - `docs/user-story/` 中每条 `US-NNNN/AC-XX` 在 `docs/domain/` 有唯一 Domain Owner。
- **生产归属子模式（`--production-ownership`）**：
  - 所有位于 `product_roots` 且未命中 `non_production_roots` / `unowned_exempt_roots` / `unowned_pending` 的 Git 跟踪生产源文件，必须落在 `ownership.md` 已登记的运行载体 `Root` 目录下（否则报 `ownership.unowned-production-file`）；
  - `unowned_pending` 中不再匹配任何未归属文件的过时条目必须报 `ownership.unowned-pending-stale`。

### 3.4 `ac-titles` — 跨文件 `US/AC` 与 `US/EX` 派生标题对齐

- 从 `docs/user-story/US-NNNN-*.md` 提取每条 `AC-XX` 的规则名（`EX-XX` 继承其所属 `AC-XX` 的规则名）。
- 扫描 `docs/`（排除 `docs/user-story/`）中的跨文件引用：
  - 表格首列仅含单个 ID 的锚点单元格必须保持裸 ID（违规：`ac-titles.anchor-cell`）；
  - 其余跨文件有效引用必须写作 `US-NNNN/AC-XX〔规则名〕` 或 `US-NNNN/EX-XX〔规则名〕`（缺标题报 `ac-titles.missing`，不一致报 `ac-titles.mismatch`，标题嵌套 ID 报 `ac-titles.nested-id`）；
  - Story 规则名不得包含 `〔`、`〕`、`|` 或 `AC-XX`/`EX-XX`（违规：`ac-titles.unsafe-rule-name`）；
  - `--fix` 从 Story 表格原地回写并重新校验。

### 3.5 `scan weak-tests` — 弱测试与空壳测试扫描

- 遍历仓库测试文件（Go `*_test.go`、Python `test_*.py`/`*_test.py`、TS/JS `*.test.*`/`*.spec.*`、Rust `*.rs`），以静态反空壳判别器识别空函数、仅跳过、无断言或永真占位测试。
- 标准输出打印未带 `@covers` 的弱测试 TSV（`state\tpath\tsymbol`），标准错误打印汇总统计；若存在任何非 `ok` 的 `@covers` 认领测试，退出码为 `1`。

## 4. 可执行 Golden Conformance Fixtures

`tools/ssot-lint/golden/` 维护规范基线夹具 `valid-repo/`，配套 `tools/ssot-lint/golden_test.go` 验证：

1. **基线全绿**：`valid-repo/` 在 `contract --all`、`readiness --verify-implementation`、`ownership`、`ownership --production-ownership`、`ac-titles`、`scan weak-tests` 全部以退出码 `0` 通过；
2. **向后兼容**：把 `.ssot-lint.json` 迁移为带已退役键（`design_surfaces`、`gitlab_issue_status_labels`）的旧 `docs/.ssot.json` 仍以退出码 `0` 通过；
3. **负向阻断矩阵**：对 7 类典型违规（未认领 `FT`、悬空 `@covers`、空壳测试、假 `PBT`、未归属生产文件、单向断裂 Seam、漂移 `AC` 标题及 `--fix` 自愈）逐一验证退出码 `1` 与规范规则码。
