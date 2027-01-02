# ssot-lint

`ssot-lint` 是一个独立、中立的 Go 单二进制静态契约检查器，供采用分层契约治理（`docs/contracts/`、`docs/architecture/`、`docs/user-story/`）的仓库在本地或 CI 中按需接入。

它**不依赖任何 Agent 插件或方法论插件**，也不要求目标仓库使用任何特定 IDE 或 AI 工作流；规则定义公开沉淀在 [spec/VERIFICATION-SPEC.md](spec/VERIFICATION-SPEC.md)，并由 [golden/](golden/) 中的可执行 Golden Conformance Fixtures 约束跨实现一致性。

## 免编译公开安装（推荐）

预编译二进制（支持 `darwin/linux/windows` × `amd64/arm64`）随 GitHub Releases 公开分发并校验 `SHA256SUMS`，无需安装 Go：

```bash
# macOS / Linux（默认安装到 ~/.local/bin/ssot-lint）
curl -fsSL https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.sh | sh -s -- --only-lint
```

```powershell
# Windows PowerShell
$env:TDLE_ONLY_LINT="1"; irm https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.ps1 | iex
```

> 运行依赖说明：扫描 Go 源码使用内置 `go/ast` 零外部依赖；扫描 TypeScript / JavaScript / Python / Rust 符号与空壳测试时需在 `PATH` 中安装 [`@ast-grep/cli`](https://ast-grep.github.io/)（如 `npm i -g @ast-grep/cli`）。

## 命令

所有命令支持全局 `--repo <dir>`、`--against <base>`（增量基线）与 `--json`（`ssot-lint/v1` 单行 JSON 报告）：

- `ssot-lint contract [paths... | --all | --against <base>]`：校验 L4 契约结构、依赖作用域、`@covers(...)` 反向认领与反空壳落点；
- `ssot-lint readiness [--check <ID> ...] [--verify-implementation] <contract paths...>`：校验显式契约及所选 `FT/PBT` 的实施就绪度（含四语言 PBT 静态锚点）；
- `ssot-lint ownership [--against <base>] [--production-ownership] [--trace <US-NNNN/AC-XX>]`（别名 `domain`、`architecture`）：校验 L3 深模块登记、双向 `## Seams` 闭合及生产源码目录归属；
- `ssot-lint ac-titles [--against <base>] [--fix]`：校验并可选原地回写跨文件 `US-NNNN/AC-XX〔规则名〕` / `EX-XX〔规则名〕` 派生标题；
- `ssot-lint scan weak-tests`：扫描仓库中未带 `@covers` 的弱测试（输出 TSV）；
- `ssot-lint version`：打印版本号。

## 零配置默认与可选 `.ssot-lint.json`

无需配置文件即可运行（自动使用内置默认扫描目录与共享前缀）。仅在仓库存在自定义源码根、跨进程服务映射或存量白名单时，在仓库根目录放置 `.ssot-lint.json`（兼容旧仓库的 `docs/.ssot.json` 只读回退，忽略已退役字段）。可选字段 `high_risk_paths`（glob/前缀列表）供 `truth-mode` / `ctl` 强制升级；解析实现见 [`FROZEN.md`](FROZEN.md)（TDLE 2.0 起规则基线冻结，仅允许该配置面与缺陷修复）。

详见 [spec/VERIFICATION-SPEC.md](spec/VERIFICATION-SPEC.md)。

## 贡献者本地构建与测试

```bash
cd tools/ssot-lint
go test -count=1 ./...
./build.sh
```
