# Truth-Driven Lifecycle Engineering (TDLE)
<!-- TDLE-2.0-BANNER -->

> **TDLE 2.0**：默认热路径继续变薄；松耦合 [`alint`](docs/tdle-2.0/alint/SETUP.md)；冻结 `ssot-lint`；Blood [`ctl`](tools/ctl/README.md)。决策卡：[`docs/tdle-2.0/decision-card.md`](docs/tdle-2.0/decision-card.md)。playbooks/principles 为 opt-in 归档。

[![CI](https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/actions/workflows/ci.yml/badge.svg)](https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/HugoSkylight/truth-driven-lifecycle-engineering)](https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | 简体中文

**TDLE（Truth-Driven Lifecycle Engineering，事实驱动生命周期开发工程）** 是一套开源、零锁定的 **Spec-Driven Development（SDD，规范驱动开发）** 与 AI 工程治理体系，原生适配 **Claude Code、OpenAI Codex、OpenCode** 等多 Agent 编码宿主，面向 AI-Native 软件工程时代对标传统 SDLC。

传统 SDLC 假设需求、架构、代码与测试由同一批工程师长期共享隐含上下文；当编码代理成为主力执行者后，四类系统性退化会迅速放大：跨会话隐含上下文丢失、设计文档与实现漂移、Agent 用空壳/永真断言凑“假绿”过门禁，以及 `AGENTS.md` 在历次事故后只增不减地堆成冲突补丁集。

TDLE 用清晰归属的分层真源（SSOT）替代口头叮嘱，遵循**零反向依赖原则**（不强迫业务仓在 CI 安装插件或写私有配置），通过 GitHub Releases 公开分发预编译跨平台本地协同运行时 `ssotctl` 与可选独立中立契约检查器 [`tools/ssot-lint/`](tools/ssot-lint/)，配套 **16 个闭集技能**、**31 条工程判断原则**与 **13 套执行剧本**。随时卸载 TDLE，业务仓库依然 100% 独立构建并通过 CI。

![TDLE 全景架构图](assets/tdle-architecture-zh.png)

---

## 核心差异点

- **零反向依赖**：TDLE 适配业务仓库，业务仓库绝不反向锁死 TDLE。卸载 TDLE 后，业务仓库的代码、测试与原生 CI 依然 100% 独立运行（见 [`ci-guardrails.md`](skills/implement/references/ci-guardrails.md)）。
- **四档渐进接入（新旧通吃）**：存量老仓可从**零新增文档（档 A）**或**单模块 1 份 25 行黑盒契约（档 B）**当天起步，随复杂度增长再平滑升至完整 `L1–L4` 治理（档 D），绝不要求停产补历史文档债。
- **编译级反假绿（Anti-Fake-Green）**：L4 契约强制声明 `Reject:` 被拦截错误实现，并由测试代码中的 `@covers(...)` 反向认领；`ssot-lint` 基于 Go `go/ast` 与 `ast-grep` 静态拦截漏认领检查、空函数/无断言壳测试、无条件跳过测试，以及缺少原生属性测试框架锚点（`rapid` / `hypothesis` / `fast-check` / `proptest!`）的假 PBT。
- **无状态多 Harness ACP 异族调度（`ssotctl peer`）**：实时 `probe` 本机可用编码宿主（Claude Code、Codex、OpenCode、Antigravity、Gemini、OMP 及自定义 ACP 对端），按**实际生效模型家族**排除同族自审，并通过 TOFU 信任、ACP 权限拦截与独立 `git worktree` 强制隔离。
- **负熵自进化复盘（`retro` Dreaming + Holdout RSI）**：并发扫描跨宿主本地会话日志（`ssotctl retro sessions`）提取探索空转与报错摩擦信号，优先执行规则减法（`PRUNE` 删陈旧、`MERGE` 合重复、`PROMOTE` 升格为静态检查并删原散文、`TUNE` 调预算），且强制配齐 `Trigger + Holdout` 留出样本防止提示词过拟合。

---

## TDLE 与主流 Spec-Driven Development（SDD）框架对比

当前开源社区的 **GitHub Spec Kit**、**BMAD-METHOD** 与 **OpenSpec** 各自解决了 AI 编码工作流中的不同切面。**TDLE** 专注于生产级仓库（新仓与存量老仓兼顾）的**零反向依赖治理、机械反假绿门禁、跨模型族独立评审与长期规则减法进化**。

| 对比维度 | **TDLE** | **GitHub Spec Kit** | **BMAD-METHOD** | **OpenSpec** |
| :--- | :--- | :--- | :--- | :--- |
| **核心理念** | 渐进式 4 档 SSOT 治理 + 机械验真 | 标准化线性流水线（宪法 → 规范 → 计划 → 任务） | 拟人化多角色敏捷团队模拟（PM / 架构师 / 开发 / QA） | 轻量级增量变更驱动（Propose → Apply → Archive） |
| **存量老项目接入** | **档 A 零文档起步**，或 **档 B 单模块 1 份契约**，按复杂度再升档 | 中等，更偏向新项目或结构化新特性 | 仪式感较重，小修小补启动成本高 | **极低摩擦**，专为存量代码增量迭代设计 |
| **仓库与 CI 耦合度** | **零反向依赖**（删掉插件仓库 100% 独立通过 CI；`ssot-lint` 独立中立可选） | 仓内需维护模板与流程产物 | 仓内需维护多角色提示词与完整敏捷文档 | 仓内维护轻量变更/归档目录 |
| **防“假绿测试”能力** | **机械 AST 门禁（`ssot-lint`）**：拦截未认领 `@covers`、无断言空壳测试、伪 PBT | 依赖 Prompt 审阅与分析循环 | 依赖 QA 角色 Agent 复核 | 依赖 Agent 对照变更自查 |
| **跨模型独立评审** | **原生支持（`ssotctl peer`）**：实时探测多宿主并自动排除同族模型自审 | 需人工切换 | 多 Persona（默认常跑在同模型上） | 需人工切换 |
| **规则膨胀治理** | **负熵进化（`retro`）**：索引跨宿主日志，优先 `PRUNE/PROMOTE` 删减规则 + 留出集校验 | 静态 `constitution.md`（人工维护） | 大量角色规范文档（人工维护） | 通过归档控制活跃增量体积 |
| **上线后真机体验验收** | **内置（`ux-acceptance`）**：5–10 个隔离 Persona 真机浏览器走查 + 可视化 HTML 报告 | 无 | 无 | 无 |
| **最适合场景** | 生产级 Monorepo、高可靠服务、需要根治规范漂移与测试作弊的团队 | 需要统一、清晰 Spec 模板流水线的团队 | 希望完整复刻企业级 PRD/敏捷流程的大团队 | 追求极简开销的个人开发者或快速迭代团队 |

---

## 生命周期与四档渐进接入

```mermaid
flowchart LR
    Intent["模糊意图 / 故障"] --> Clarity["clarity<br/>(领域定名与前提质疑)"]
    Clarity --> TierSelect{"选择接入档位"}

    TierSelect -->|"档 A：零文档通用档"| Playbooks["engineering-playbooks<br/>bug-fix / perf / unslop"]
    TierSelect -->|"档 B：Contract-First 切片档"| L4["to-contract (L4)<br/>Seams + FT/PBT + Reject"]
    TierSelect -->|"档 C / D：业务与架构分层"| L12["to-outcome & to-story<br/>(L1 使命 / L2 故事 AC-EX)"]

    L12 --> L3["to-architecture (L3)<br/>深模块归属与双向 Seams"]
    L3 --> L4
    L4 --> Plan["to-plan<br/>(多 Unit 写面互斥 DAG)"]
    L4 --> Impl["implement<br/>(Red-First + 三层 Proof)"]
    Plan --> Impl
    Playbooks --> Review["code-review & unslop<br/>(独立评审 + L1-L5 安全置信梯)"]
    Impl --> Review
    Review --> Ship["ship-workflow & ux-acceptance<br/>(PR/MR 看护 + 多 Persona 真机走查)"]
    Ship --> Retro["retro (Harness RSI)<br/>Dreaming 减法修剪 + Holdout 验证"]
```

| 档位 | 适用场景 | 仓库最少真源物 | 启用的核心链路 |
| :--- | :--- | :--- | :--- |
| **档 A · 零文档通用工程档** | 存量旧仓首日排障、小修、独立脚本 | **零新增文档** | `clarity` · `engineering-playbooks` · `engineering-principles` · `unslop` · `code-review` · `ship-workflow` · `retro` |
| **档 B · 契约先行切片档（Contract-First）** | 小服务/CLI 新项目，或存量老仓绞杀收编单个高危模块 | **仅 1 份契约**（`docs/contracts/<slug>-contract.md`）+ 测试 `@covers(...)` | `to-contract`（无需先建 `L1–L3`）→ `implement` → 原生 CI（按需选配 `ssot-lint contract` / `readiness`） |
| **档 C · 业务故事 + 轻量契约档** | 业务规则多、但模块边界直观的单体或中型项目 | `docs/user-story/` + `docs/contracts/` | `to-story` → `to-contract`（`L3/L4` 合层）→ `implement` |
| **档 D · 全量四层企业 SSOT 档** | 多运行载体、强并发状态机、多人长期演进系统 | `MISSION.md` + `user-story/` + `architecture/` + `contracts/` | `to-outcome` → `to-story` → `to-architecture` → `to-contract`（按需 Quint/Lean）→ `to-plan` → `implement` → `ux-acceptance` → `retro` |

`ssot-lint contract` 会根据仓库磁盘目录自动识别档 B / C / D，无需手动切换模式开关（详见 [`adoption.md`](skills/truth-mode/references/adoption.md)）。

---

## 3 分钟上手：Contract-First 与反假绿闭环（档 B）

无需提前铺设整套架构目录，只为当前改动切片建立 1 份黑盒契约并用真实测试认领：

**1. 声明黑盒不变量、接缝与 `Reject:` 防线（`docs/contracts/order-core-contract.md`）：**

````markdown
# Order Core L4 Contract

## 1. 契约边界
- **Contract slug**: `order-core`
- **Non-goals**: 不包含传输层协议解析。
- **Implementation freedom**: 内部账本数据结构与单号生成算法自由。

### 不变量与禁止漂移
- 已创建订单的金额必须严格大于零，非正金额输入不得写入账本。

## 2. 设计图
### 类图
```mermaid
classDiagram
    class OrderService {
        <<seam>>
        +create(amount int) Order
    }
```

## 3. 验证账本
### FT
| ID | Seam 与上游锚点 | 规则与防线 |
|---|---|---|
| `FT-01` | `OrderService` | 正金额请求创建订单并读回一致金额。Reject: 返回零金额或未落账 |
| `FT-02` | `OrderService` | 零或负金额请求显式报错且不落账。Reject: 静默接受非正金额 |

### PBT
| ID | 不变量锚点 | ForAll | Hold |
|---|---|---|---|
| `PBT-01` | `INV-01` | 任意整数金额 `amount <= 0` | `OrderService.create(amount)` 始终拒绝且账本长度不变 |
````

**2. 在测试源码中用 `@covers(...)` 反向认领（`tests/test_orders.py`）：**

```python
from hypothesis import given, strategies as st
from src.orders import OrderService

# @covers(order-core/FT-01)
def test_create_order_persists_positive_amount():
    svc = OrderService()
    order = svc.create(100)
    assert order["amount"] == 100
    assert len(svc.orders) == 1

# @covers(order-core/PBT-01)
@given(amount=st.integers(max_value=0))
def test_non_positive_amounts_never_persist(amount: int):
    svc = OrderService()
    try:
        svc.create(amount)
        raised = False
    except ValueError:
        raised = True
    assert raised is True
    assert len(svc.orders) == 0
```

**3. 机械核验闭合度（直接拦截漏认领与空壳假绿）：**

```bash
ssot-lint readiness --verify-implementation docs/contracts/order-core-contract.md
```

若 `FT-02` 未被任何测试认领、`@covers(...)` 指向不存在的条目、测试函数是 `pass` 或无失败路径的空壳断言，或 `PBT-01` 缺少真实属性生成器（`@given` / `rapid` / `fc.assert` / `proptest!`），`ssot-lint` 直接以退出码 `1` 阻断并输出精确违规码。

![ssot-lint 机械拦截假绿测试与修复收绿演示](assets/tdle-anti-fake-green-demo.gif)

---

## 安装（公开源预编译二进制，零 Go 编译）

[GitHub Releases](https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest) 公开托管 **macOS、Linux、Windows（`amd64` 与 `arm64` 全 6 平台）** 静态二进制并校验 `SHA256SUMS`，**使用者全程无需安装 Go**。

### 方式一：一键脚本安装 `ssotctl`（零 Go / 零 Node 依赖）

**macOS / Linux（`arm64` & `amd64`）：**

```bash
curl -fsSL https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.sh | sh

# 进入业务仓库初始化技能（可交互选择，或传 --scope project|user）
cd /path/to/your-project
ssotctl init
```

**Windows PowerShell（`amd64` & `arm64`）：**

```powershell
irm https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.ps1 | iex

cd C:\path\to\your-project
ssotctl init
```

- `--scope project`：将内嵌的 16 个 TDLE 技能写入 `<repo>/.agents/skills/`（Codex、OpenCode、OMP 直接读取），并在 `.claude/skills/<skill>` 建立符号链接（Windows 为复制），随 Git 提交供团队共享；文件哈希记录于 `.agents/skills/.tdle-manifest.json`，升级时自动保护本地手改文件。
- `--scope user`：安装至用户主目录 `~`，本机所有仓库通用。
- 代理支持：受限网络可传 `install.sh --proxy <host:port>`，或设置环境变量 `TDLE_PROXY` / `SSOTCTL_PROXY` / `HTTPS_PROXY`。

### 方式二：通过 `skills.sh` 或 `npx` 直接安装（Node.js 18+）

通过 [skills.sh 索引页](https://www.skills.sh/hugoskylight/truth-driven-lifecycle-engineering) 一键将全部 16 个技能安装至 Claude Code、Codex、Cursor、OpenCode、Antigravity 等宿主：

```bash
npx skills add HugoSkylight/truth-driven-lifecycle-engineering
```

或使用 `npx` 从公开 GitHub Releases 自动拉取当前版本预编译 `ssotctl` 二进制、校验 SHA-256 并执行初始化：

```bash
cd /path/to/your-project
npx -y -p "git+https://github.com/HugoSkylight/truth-driven-lifecycle-engineering.git" ssotctl init
```

### 方式三：宿主插件市场安装

#### Claude Code

```bash
claude plugin marketplace add "https://github.com/HugoSkylight/truth-driven-lifecycle-engineering.git#main"
claude plugin install tdle@tdle-marketplace
```

#### OpenAI Codex

```bash
codex plugin marketplace add https://github.com/HugoSkylight/truth-driven-lifecycle-engineering.git --ref main
codex plugin add tdle@tdle-marketplace
```

#### OpenCode

详见 [.opencode/INSTALL.md](./.opencode/INSTALL.md)。

> **插件启动器说明（`bin/ssotctl.mjs`）**：在包含 `docs/contracts/`、`docs/user-story/`、`docs/architecture/`、`docs/MISSION.md` 或 `.ssot-lint.json` 的仓库启动会话时，`SessionStart` 钩子自动注入轻量路由提示（非 SSOT 仓库保持零输出），并在后台免鉴权预取对应平台 `ssotctl` 经 `crypto.timingSafeEqual` 校验后缓存至 `~/.cache/ssotctl/<version>/`。离线环境可通过 `SSOTCTL_BIN=/path/to/ssotctl` 指定本地二进制，或设 `SSOTCTL_NO_PREFETCH=1` 关闭预取。

---

## 日常开箱对话示例

安装后可通过 `truth-mode` 自动路由，也可直接点名技能：

- **想法还模糊时，先打磨边界与外部验收（`clarity`）**：
  > “用 `clarity` 帮我推敲一下 Webhook 投递失败重试的设计：质疑我的默认前提，统一领域术语并给出客观验收标准。”
- **接手存量老模块，先止血再单切片立契约（档 B 绞杀者接入）**：
  > “先用 `unslop` 只读体检 `internal/billing/settlement` 的补丁债，再按 Contract-First（`to-contract`）为它的幂等结算边界立第一份黑盒契约。”
- **按契约执行 Red-first 与三层实证落地（`implement`）**：
  > “按 `implement` 落地 `docs/contracts/order-core-contract.md`：先写 `@covers` 红测确认因缺口变红，再写最小实现收绿并汇报 Static / Behavior / Live 证据。”
- **跨模型异族独立评审与周期性规则减熵（`code-review` / `retro`）**：
  > “通过 `ssotctl peer probe` 选一个异族高阶模型，对 `origin/main...HEAD` 跑一轮 `code-review`。”
  > “跑 `ssotctl retro sessions` 索引最近 7 天跨宿主高摩擦会话，按 `retro` Dreaming 模式给出带 Holdout 验证的规则删减与升格建议。”

---

## 技能矩阵（16 个闭集技能）

| 阶段 | 技能 | 职责 |
| :--- | :--- | :--- |
| **统一模式与路由** | [`truth-mode`](skills/truth-mode/SKILL.md) | 唯一入口：四层 SSOT 环节与事实归属判定、2×2 渐进接入（[`adoption.md`](skills/truth-mode/references/adoption.md)）、8 张多模型工作流卡（`council` / `interrogate` / `arena` / `swarm` 等）、[`worker.md`](skills/truth-mode/worker.md) 子代理协议与多 Harness ACP 派发（[`dispatch.md`](skills/truth-mode/references/dispatch.md)） |
| **前置澄清** | [`clarity`](skills/clarity/SKILL.md) | 用领域词汇定名、证伪隐含假设、沿决策树逐枝碰撞并确立外部验收标准（仅产出 `candidate`，不写 SSOT） |
| **设计与计划** | [`to-outcome`](skills/to-outcome/SKILL.md) | `L1` Mission 与 `L2` Outcome / User Journey（含 `UJ-NN.DXX` 决策分叉流程图） |
| | [`to-story`](skills/to-story/SKILL.md) | `L2` SPIDR `Path` 主干 / `Rule` 旁路故事与二元 EARS `AC-XX` / `EX-XX` 实例表 |
| | [`to-architecture`](skills/to-architecture/SKILL.md) | `L3` 深模块归属（`ownership.md`）、4 列双向闭合 `## Seams`、`system-overview.md` 与按需领域模型 `docs/domain/` |
| | [`to-contract`](skills/to-contract/SKILL.md) | `L4` 薄黑盒 Coding Design Contract（类图/状态机/时序 + `FT/PBT` 账本 + 按需 Quint/Lean 模型）；支持独立 Contract-First 模式 |
| | [`to-plan`](skills/to-plan/SKILL.md) | Delivery Plan DAG 与写面互斥原子 Unit 拆分 |
| | [`to-design`](skills/to-design/SKILL.md) | `L2` UX 定稿原型（`docs/design/UX-NN`，可渲染静态 HTML 与视觉设计图双形态）与 UX 语境驱动的 UI 设计契约（`DESIGN.md` + CSS `:root`）；做 `UI/UX == US/UJ` 双向交叉验证、静态样式检查与真实渲染几何验收 |
| **实施、评审与演进** | [`implement`](skills/implement/SKILL.md) | Red-first Unit 实施、就绪度预检、风险触发变异测试与三层 Proof（Static / Behavior / Live）验收 |
| | [`engineering-principles`](skills/engineering-principles/SKILL.md) | 31 条单跳按需读取的工程判断原则（仅在真实两难时深读 0–2 篇，严禁批量扫读） |
| | [`engineering-playbooks`](skills/engineering-playbooks/SKILL.md) | 13 套专项执行剧本（`bug-fix`、`perf-issue`、`hillclimb`、`runtime-forensics`、`prototype`、`babysit`、`chain-audit`、`eval` 等，非 SSOT 仓通用） |
| | [`unslop`](skills/unslop/SKILL.md) | 反 Slop 单跳入口：`writing`（清晰写作去 AI 腔）、`code`（增量简化与存量只读反补丁债）、`design`（反过度抽象与去模板味） |
| | [`code-review`](skills/code-review/SKILL.md) | 独立高阶评审及必要的有界增量复审，配备 `L1–L5` 安全置信梯（`nit` 一律附理由 `dismissed`，严防讨好式扩写面） |
| | [`ship-workflow`](skills/ship-workflow/SKILL.md) | 双轴识别代码托管（GitHub / GitLab）× 任务系统（Issues / Linear / Jira / Notion / 飞书）、硬确认门与写后 Read-back |
| | [`ux-acceptance`](skills/ux-acceptance/SKILL.md) | 部署后派 5–10 个无上帝视角 Persona 在真实浏览器走查，机械审计记录并生成自包含 HTML 可视化报告 |
| | [`retro`](skills/retro/SKILL.md) | 跨 Harness 会话复盘与周期性 Dreaming 规则修剪（`PRUNE / MERGE / PROMOTE / TUNE`），强制 `Trigger + Holdout` 防过拟合 |

---

## 命令行参考

### 本地 Agent 运行时：`ssotctl`

```text
ssotctl init [--scope project|user] [--force] [--bin-dir <dir>] [--no-bin]
ssotctl peer discover | probe | register | trust | run
ssotctl retro sessions [--days 7] [--all-repos] [--harness claude,codex,omp,antigravity] [--extra-dir label=dir]
ssotctl setup check
ssotctl setup configure-models --document <file>
ssotctl version
```

所有命令均支持 `--repo <dir>` 与 `--json`。

### 独立中立契约检查器：`ssot-lint`（可选 Tier 3）

业务仓 CI 无需安装 TDLE 或运行 `ssotctl`（详见 [分层 CI 护栏配方](skills/implement/references/ci-guardrails.md)）；采用多契约强闭合的重度仓库可在 CI 按需一键安装预编译 `ssot-lint`：

```bash
curl -fsSL https://github.com/HugoSkylight/truth-driven-lifecycle-engineering/releases/latest/download/install.sh | sh -s -- --only-lint
```

> Go 测试扫描使用内置 `go/ast` 零外部依赖；扫描 TypeScript / JavaScript / Python / Rust 符号与空壳测试需在 `PATH` 中安装 [`@ast-grep/cli`](https://ast-grep.github.io/)（如 `npm i -g @ast-grep/cli`）。

```text
ssot-lint contract [paths... | --all | --against <base>]
ssot-lint readiness [--check <ID> ...] [--verify-implementation] <contract paths...>
ssot-lint ownership [--against <base>] [--production-ownership]
ssot-lint ac-titles [--against <base>] [--fix]
ssot-lint scan weak-tests
ssot-lint version
```

<details>
<summary><strong>可选 <code>.ssot-lint.json</code> 配置（默认零配置运行）</strong></summary>

`ssot-lint` 开箱零配置运行。仅当重度契约仓存在自定义源码根目录或存量未认领白名单时，按需在仓库根目录放置 `.ssot-lint.json`（兼容旧 `docs/.ssot.json` 只读回退，详见 [`project.md`](skills/truth-mode/references/project.md) 与 [`VERIFICATION-SPEC.md`](tools/ssot-lint/spec/VERIFICATION-SPEC.md)）：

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

</details>

---

## 常见问题（FAQ）

### 什么是 Truth-Driven Lifecycle Engineering（TDLE）？
Truth-Driven Lifecycle Engineering（TDLE，事实驱动生命周期开发工程）是一套开源的 Spec-Driven Development（SDD）与 AI 工程治理体系，适配 Claude Code、OpenAI Codex、OpenCode 等多编码宿主。它通过渐进式四档 SSOT 契约、纯 Go 本地多宿主运行时（`ssotctl`）以及可选的独立 AST 检查器（`ssot-lint`），根治跨会话失忆、规范漂移、空壳“假绿”测试与 `AGENTS.md` 规则膨胀。

### 接入 TDLE 会锁死业务仓库或 CI 流水线吗？
不会。TDLE 严格遵循**零反向依赖原则**：业务仓库无需在 CI 安装 TDLE、无需在 `AGENTS.md` 硬编码插件名，也不强制维护私有配置文件。需要多契约强闭合校验的团队可按需在 CI 中独立引入中立二进制 `ssot-lint`，或完全沿用语言原生 Linter 与测试套件。

### 存量老项目（Brownfield）没有文档，可以直接用 TDLE 吗？
可以。TDLE 支持四档渐进接入：老项目可以从**档 A（零新增文档）**当天起步，直接使用 `clarity`、`engineering-playbooks`、`unslop` 和 `code-review`；也可以用**档 B（Contract-First）**只为单个高危模块补 1 份黑盒 L4 契约，完全不必停产补历史文档债。

### TDLE 如何阻止 AI Agent 写出“假绿”空壳测试？
L4 契约强制为每条检查声明 `Reject:` 失败防线，并要求真实测试通过 `@covers(<contract>/<ID>)` 反向认领。独立工具 `ssot-lint` 通过 Go `go/ast` 与 `ast-grep` 对测试代码做静态检查，一旦发现漏认领检查、无断言空壳测试、无条件跳过或缺少原生属性测试框架（`rapid` / `hypothesis` / `fast-check` / `proptest!`）的伪 PBT，直接阻断 CI。

---

## 仓库结构

```text
truth-driven-lifecycle-engineering/
├── .claude-plugin/       # Claude Code 插件与市场清单
├── .codex-plugin/        # OpenAI Codex 插件清单
├── .agents/plugins/      # Codex 市场清单
├── .opencode/            # OpenCode 插件入口与安装说明
├── .github/workflows/    # CI 与 6 平台自动公开发版工作流
├── hooks/                # SessionStart 钩子（SSOT 仓库探测与 ssotctl 后台预取）
├── bin/                  # Node 启动器（公开源免鉴权优先、代理穿透、SHA-256 校验）
├── scripts/              # 零编译公开安装脚本（install.sh / install.ps1）
├── cli/                  # ssotctl 纯 Go 本地多 Harness 协同运行时
├── tools/ssot-lint/      # 独立中立契约 Linter、规范与 Golden 一致性夹具
├── skills/               # 16 个闭集全生命周期工程技能
├── test/                 # 技能图谱、零泄露与安装器机械契约测试
└── LICENSE / NOTICE.md   # MIT 许可证与上游项目致谢
```

---

## 贡献者本地开发

以下工具链**仅在开发 TDLE 仓库本身时需要**：

```bash
test -z "$(gofmt -l .)"
go vet ./... && go test -count=1 ./...
(cd tools/ssot-lint && go vet ./... && go test -count=1 ./...)

./cli/build.sh --version 1.0.4
./tools/ssot-lint/build.sh --version 1.0.4

npm install && npm test
```

---

## 开源协议与致谢

本项目基于 **[MIT License](LICENSE)** 开源，Copyright (c) 2026 Hugo Light (`HugoSkylight`)。

工程原则、执行剧本与部分工作流对上游 MIT 开源项目（`pstack`、`cursor-team-kit`、`pstack-claude`、`mattpocock/skills`）的溯源与致谢详见 **[NOTICE.md](NOTICE.md)**。
