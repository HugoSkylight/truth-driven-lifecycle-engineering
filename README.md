# Truth-Driven Lifecycle Engineering (TDLE)

**Truth-Driven Lifecycle Engineering (TDLE｜事实驱动生命周期开发工程)** 是面向 AI-Native 软件工程时代、对标传统 SDLC 的全生命周期研发治理体系与执行引擎。

传统 SDLC 假设需求、架构、代码与测试由同一群人长期同步维护；当编码代理成为主力执行者，隐含上下文流失、文档漂移、空壳测试与多模型协作失真会迅速放大。TDLE 把系统事实拆成清晰归属的 SSOT 层级，遵循**零反向依赖原则**（不强迫业务仓安装 TDLE、写专用配置文件或在 CI 绑定插件二进制），通过 GitHub Releases 公开分发零编译跨平台运行时 `ssotctl` 与可选独立中立契约检查器 [`tools/ssot-lint/`](tools/ssot-lint/)，配套 16 个精简技能、31 条工程判断原则与 12 套执行剧本，覆盖从模糊意图到上线复盘的完整生命周期。

---

## 核心设计

- **零反向依赖 + 渐进式原生 CI 护栏**：业务仓无需安装 TDLE、无需维护 `docs/.ssot.json` 或在 CI 强绑插件工具；CI 护栏按 [`skills/implement/references/ci-guardrails.md`](skills/implement/references/ci-guardrails.md) 落地语言原生/业界标准工具，删掉 TDLE 后业务仓依然 100% 独立运行。
- **2×2 渐进接入（新/旧项目 × 简单/复杂系统）**：不强制重仪式；简单项目或存量旧项目可直接从 Tier 0（原则/剧本/反 Slop）或 Tier 1（Contract-First 独立契约，零前置 `docs/user-story/` 门槛）起步，按复杂度平滑升级到 L1–L4 全栈治理（见 [`skills/truth-mode/references/adoption.md`](skills/truth-mode/references/adoption.md)）。
- **免编译公开二进制分发（`ssotctl` & `ssot-lint`）**：GitHub Actions 自动构建并发布 macOS、Linux、Windows（`amd64` + `arm64` 全 6 平台）预编译单二进制与 `SHA256SUMS`；用户无需安装 Go 或本地编译，一键安装或装入宿主插件即可开箱运行。
- **可选独立中立契约 Linter `tools/ssot-lint/`**：与插件零 Go 依赖，基于 `go/ast` 与 `ast-grep` 实现多语言测试认领与弱测试反空壳扫描，附可移植规范 [`VERIFICATION-SPEC.md`](tools/ssot-lint/spec/VERIFICATION-SPEC.md) 与 Golden 夹具，仅重度契约仓按需选用。
- **跨宿主、跨代码托管与项目协同平台**：同时支持 Claude Code、OpenAI Codex、OpenCode、Antigravity 等编码宿主；`ship-workflow` 双轴识别 GitHub / GitLab 与 Linear / Jira / Notion 等协作平台。

---

## 安装与使用（公开源免编译）

全平台预编译二进制由 GitHub Releases 公开托管并经 `SHA256SUMS` 校验，**使用者无需安装 Go，也无需本地编译**。

### 方式一：公开 Release 一键安装 `ssotctl`（零 Go / 零 Node 依赖）

**macOS / Linux（`arm64` & `amd64`）：**

```bash
curl -fsSL https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.sh | sh

# 在目标业务仓库初始化技能（交互选择 project 或 user 范围，也可传 --scope project|user）
cd /path/to/your-project
ssotctl init
```

**Windows PowerShell（`amd64` & `arm64`）：**

```powershell
irm https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.ps1 | iex

cd C:\path\to\your-project
ssotctl init
```

- **本项目（`--scope project`）**：将 16 个 TDLE 技能写入 `<repo>/.agents/skills/`（Codex、OpenCode、OMP 直接读取），并在 `.claude/skills/<skill>` 建立符号链接（Windows 为复制），随 Git 提交，团队共享。
- **用户目录（`--scope user`）**：写入 `~`，本机所有项目通用。
- 技能随 Go `embed.FS` 编译进 `ssotctl` 单二进制，版本天然一致；安装清单记录在 `.agents/skills/.tdle-manifest.json`，升级时重跑即可并自动检测手改冲突。

### 方式二：通过 `npx` 直接初始化（适合已有 Node.js 18+ 环境）

无需预先安装 `ssotctl`，启动器会自动从公开 GitHub Releases 拉取当前版本的预编译二进制、校验 SHA-256 并完成安装：

```bash
cd /path/to/your-project
npx -y -p "git+https://github.com/HugoSkylight/truth-driven-lifecycle-engineering.git" ssotctl init
```

### 方式三：宿主插件市场安装

#### Claude Code 插件

```bash
claude plugin marketplace add "https://github.com/HugoSkylight/truth-driven-lifecycle-engineering.git#main"
claude plugin install tdle@tdle-marketplace
```

#### OpenAI Codex 插件

```bash
codex plugin marketplace add https://github.com/HugoSkylight/truth-driven-lifecycle-engineering.git --ref main
codex plugin add tdle@tdle-marketplace
```

#### OpenCode 插件

详见 [.opencode/INSTALL.md](./.opencode/INSTALL.md)。

### 启动器与公开分发机制（`bin/ssotctl.mjs`）

安装插件后，在包含 `docs/contracts/`、`docs/user-story/`、`docs/architecture/`、`docs/MISSION.md` 或 `.ssot-lint.json`（兼容旧 `docs/.ssot.json`）的仓库中启动会话时，`SessionStart` 钩子会注入极简路由提示，并在后台按插件版本从公开 GitHub Releases 免鉴权下载对应平台的 `ssotctl` 二进制（支持 `darwin/linux/windows` × `amd64/arm64` 共 6 平台），以 `crypto.timingSafeEqual` 校验 `SHA256SUMS` 后缓存到 `~/.cache/ssotctl/<version>/`（Windows 为 `%LOCALAPPDATA%\ssotctl\<version>\`）。

- 启动器需要 Node.js 18+（使用全局 `fetch`）；Python 3.9+ 仅在运行保留的 3 个辅助脚本（`ux-acceptance` 审计与报告、`ship-workflow/scripts/issue-desc-edit.py`）时需要。
- 默认走 GitHub Releases 公开源免鉴权直连下载（不受本机过期 Token 或 GitHub API 匿名限流影响）；网络受限环境原生支持代理（`SSOTCTL_PROXY` / `TDLE_PROXY` / `HTTPS_PROXY` / `ALL_PROXY`，`install.sh` 亦支持 `--proxy <host:port>`）；若企业内网使用私有镜像或私有 Fork，可通过 `SSOTCTL_BASE_URL` / `SSOTCTL_GITHUB_API_URL` 与 `SSOTCTL_TOKEN`（或 `GH_TOKEN` / `GITHUB_TOKEN` / `gh auth token`）覆盖。
- 离线或本地调试可用 `SSOTCTL_BIN=/path/to/ssotctl` 直接指定二进制；设置 `SSOTCTL_NO_PREFETCH=1` 可关闭会话启动时的后台预取。

---

## 命令一览

### 本地 Agent 运行时 `ssotctl`

`<ssotctl>` 在 `PATH` 中存在 `ssotctl` 时即 `ssotctl`，否则通过插件启动器 `node <tdle-root>/bin/ssotctl.mjs` 调用：

- `<ssotctl> init [--scope project|user] [--force] [--bin-dir <dir>] [--no-bin]`
- `<ssotctl> peer discover|probe|register|trust|run`（无状态多 Harness 自发现、实时 ACP/CLI 模型探测、TOFU 信任与只读/worktree 护栏）
- `<ssotctl> retro sessions [--days 7] [--all-repos] [--harness ...] [--extra-dir label=dir]`（跨 Harness 只读原生会话索引与探索空转/报错信号排行，默认锁当前仓）
- `<ssotctl> setup check`，`<ssotctl> setup configure-models --document <file>`
- `<ssotctl> version`

所有命令接受全局 `--repo <dir>` 与 `--json`。

### 独立中立契约 Linter `ssot-lint`（可选 Tier 3，免编译一键安装）

业务仓 CI 无需安装 TDLE 或运行 `ssotctl`，按 [`skills/implement/references/ci-guardrails.md`](skills/implement/references/ci-guardrails.md) 使用原生工具即可；重度契约仓可按需从公开 GitHub Releases 一键安装预编译的独立中立二进制 `ssot-lint`（定义见 [`tools/ssot-lint/`](tools/ssot-lint/)）：

```bash
# 仅安装 ssot-lint（适合业务仓 CI 流水线）
curl -fsSL https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.sh | sh -s -- --only-lint

# 或同时安装 ssotctl 与 ssot-lint
curl -fsSL https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.sh | sh -s -- --with-lint
```

> 说明：`ssot-lint` 扫描 Go 测试使用内置 `go/ast` 零外部依赖；扫描 TypeScript / JavaScript / Python / Rust 符号与空壳测试时需在 `PATH` 中提供 [`@ast-grep/cli`](https://ast-grep.github.io/)（如 `npm i -g @ast-grep/cli`）。

- `ssot-lint contract [paths... | --all | --against <base>]`
- `ssot-lint readiness [--check <ID> ...] [--verify-implementation] <contract paths...>`
- `ssot-lint ownership [--against <base>] [--production-ownership]`（别名 `domain`）
- `ssot-lint ac-titles [--against <base>] [--fix]`
- `ssot-lint scan weak-tests`
- `ssot-lint version`

---

## 仓库结构

```text
truth-driven-lifecycle-engineering/
├── .claude-plugin/              # Claude Code 插件与市场清单
├── .codex-plugin/               # Codex 插件清单
├── .agents/plugins/             # Codex 市场清单
├── .opencode/                   # OpenCode 插件入口与安装说明
├── .github/workflows/           # CI 与自动公开发版工作流（构建并发布 6 平台预编译二进制）
├── hooks/                       # SessionStart 钩子：SSOT 仓库按需注入路由提示并后台预取 ssotctl
├── bin/                         # ssotctl Node 启动器与单测（公开源免鉴权优先 + SHA256SUMS 校验）
├── scripts/                     # 零编译公开安装脚本（install.sh / install.ps1）
├── cli/                         # ssotctl 纯 Go 源码（仅本地协同）与 6 平台构建脚本 cli/build.sh
├── tools/ssot-lint/             # 独立中立契约 Linter（零依赖插件，含 ast-grep 扫描、规范与 Golden 夹具）
├── skills/                      # 16 个闭集全生命周期工程技能
├── test/                        # TDLE 仓库机械契约与零泄露测试
├── LICENSE / NOTICE.md          # MIT 开源许可证与上游致谢声明
├── assets.go                    # 将 skills/ 嵌入 ssotctl 二进制
├── go.mod / go.sum              # Go 模块定义
└── package.json                 # Node ESM 入口、bin 声明与测试脚本
```

---

## 技能矩阵（16 个）

| 阶段 | 技能 | 职责 |
|---|---|---|
| **统一模式与路由** | `truth-mode` | TDLE 唯一入口：四层 SSOT 环节与事实归属判定、2×2 渐进接入（`adoption.md`）、多模型路由卡片、`worker.md` 协议、按需多 Harness/ACP 循证派发（`dispatch.md`）与 `SessionStart` 配置 |
| **前置澄清** | `clarity` | 意图模糊时自动触发：用专业领域词汇定型、补盲区、立外部验收标准并重写需求 |
| **四层设计与计划** | `to-outcome` | L1 Mission 与 L2 Outcome / User Journey（含 `UJ-NN.DXX` 流程图）产出与校验 |
| | `to-story` | L2 User Story（SPIDR `Path`/`Rule` + `AC/EX`）产出与校验 |
| | `to-architecture` | L3 深模块架构（`ownership.md`、`modules/` 4 列 `## Seams`、`system-overview.md`）与按需领域模型（`docs/domain/`）；支持轻量合层直入 `to-contract` |
| | `to-contract` | L4 薄黑盒 Coding Design Contract（UML/状态机/时序 + `FT/PBT` 台账 + 按需 Quint/Lean 模型）、`@covers(...)` 反向认领与图谱反空壳校验；支持 Contract-First 独立契约 |
| | `to-plan` | Delivery Plan DAG / 原子 Unit 拆分与基于原生 CLI + Git ancestry 的前沿核对 |
| | `to-design` | 前端工程治理 `DESIGN.md` 7 键契约、前端原生 token 单测 / `stylelint` 校验与真实渲染几何验收 |
| **实施、评审与收尾** | `implement` | 已接受 L4 Unit 实施、就绪度预检与三层 Proof（Static / Behavior / Live）验收 |
| | `engineering-principles` | 31 条按需单跳读取的全生命周期工程判断原则库 |
| | `engineering-playbooks` | 12 套按需单跳读取的专项工程执行剧本库（排障/性能、原型/视觉、MR/PR 看护/续接、Skill 编写与盲测，非 SSOT 仓库通用） |
| | `unslop` | 统一反 Slop 单跳入口：`writing`（全场景清晰写作与去 AI 腔）、`code`（diff 局部简化与存量只读反补丁债）、`design`（架构与 UI 去模板味） |
| | `code-review` | 单轨高阶独立代码与契约符合性评审（含 L1–L5 安全置信阶梯） |
| | `ship-workflow` | 跨平台代码交付与任务协同工作流（双轴识别 GitHub / GitLab 与 Linear / Jira / Notion 等、首次引导、硬确认门与交付拓扑） |
| | `ux-acceptance` | 交付部署后 5–10 个独立 Persona 真实浏览器走查、自包含 HTML 报告与可判定体验验收门禁，问题回流并由同一 Persona 复跑 |
| | `retro` | 会话/Unit 复盘与周期性 Harness RSI：跨 Harness 会话索引、遥测与摩擦度消费、Dreaming 减法修剪过时规则及 Holdout 留出验证防过拟合 |

---

## 目标业务仓零配置默认与可选 `.ssot-lint.json`

普通仓库使用 TDLE **无需任何配置文件**。`ssotctl` 默认通过 `git rev-parse --show-toplevel` 定位目标业务仓库（非 Git 目录回退当前目录），也支持 `--repo <dir>`。

仅当重度契约仓显式接入独立中立工具 `ssot-lint` 且存在非推导业务映射或存量债务白名单时，按需在仓库根目录放可选的 `.ssot-lint.json`（省略则全用约定默认值；历史项目既有 `docs/.ssot.json` 仍受 `ssot-lint` 只读兼容，忽略已退役键；详见 [`skills/truth-mode/references/project.md`](skills/truth-mode/references/project.md)）：

```json
{
  "product_roots": ["apps/", "services/", "pkg/", "api/", "src/", "cmd/", "internal/"],
  "non_production_roots": [],
  "unowned_exempt_roots": {},
  "unowned_pending": {},
  "source_roots": ["apps", "services", "pkg", "src", "cmd", "internal", "lib", "api", "tools", "gen"],
  "parsed_anchor_markers": [],
  "scan_roots": ["apps", "services", "pkg", "src", "cmd", "internal", "lib", "api", "tools", "deploy", "tests", "e2e"],
  "shared_prefixes": ["pkg/**", "gen/**", "tools/**", "deploy/**", "tests/**", "e2e/**"],
  "e2e_proto_service_map": {},
  "e2e_runtime_peer_patterns": {},
  "e2e_harness_runtimes": []
}
```

---

## 贡献者本地开发与验证

仅在参与 TDLE 本身开发时需要 Go 与 Node 工具链（日常使用者请直接采用上文预编译安装方式）：

```bash
# Go 格式、静态检查与全量单测（ssotctl + tools/ssot-lint）
test -z "$(gofmt -l .)"
go vet ./...
go test -count=1 ./...
(cd tools/ssot-lint && go vet ./... && go test -count=1 ./...)

# 跨平台构建 6 平台二进制 + SHA256SUMS
./cli/build.sh --version 1.0.4
./tools/ssot-lint/build.sh --version 1.0.4

# Node 启动器 + 技能契约 + 保留 Python 单元测试
npm install
npm test
```

---

## 开源协议与致谢（License & Attribution）

本项目基于 **[MIT License](LICENSE)** 开源，Copyright (c) 2026 Hugo Light (`HugoSkylight`)。

工程原则、执行剧本与部分工作流对上游 MIT 开源项目（`pstack`、`cursor-team-kit`、`pstack-claude`、`mattpocock/skills`）的溯源与致谢详见 **[NOTICE.md](NOTICE.md)**。
