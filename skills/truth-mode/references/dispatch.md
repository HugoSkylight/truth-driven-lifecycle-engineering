# Multi-Harness Dispatch & Host Configuration

替代静态前置配置问卷与写死模型清单：默认**零配置**留在当前宿主直接执行，需要异族复核、高开放度难题或跨 Harness 协同能力时按对称对等协议动态路由，不绑定任何单一宿主或外部工具。

## 1. 对称协同与无感动态路由

- **对称主从（零宿主绑定）**：当下用户打开的宿主即主控（Coordinator），本机已安装且可用的其余 Harness 动态构成候选对端池（Peer Pool）；自动识别并跳过当前宿主自身，换用任何新宿主规则零迁移成本。
- **按开放度与独立性分流（不按静态工种写死）**：
  - `well-defined-exec`：目标、改点与验收都明确的单步/单 Unit 执行 → 留在当前宿主主力模型，零切换开销；
  - `open-ended`：根因未知、复杂并发/状态机排查、重大架构取舍 → 触发动态寻优；
  - `independent-review`：独立异族评审与会审（`code-review`、`council`、`interrogate`）→ 必须寻找异于作者模型家族的对端破同源盲区；
  - `browser-visual`：多模态真实浏览器走查（`ux-acceptance`、`visual-parity`）→ 要求对端具备真实视觉能力。
- **实时外部先验缓存（与时俱进 + 防投毒）**：
  - 能力画像主键为 **`(harness, model_family, dimension)`**（同时刻画模型能力与原生 Harness 工具适配度），绝不在 Skill 正文中写死具体模型排名。
  - 实时调研结果缓存到宿主无关的本机路径（如 `~/.config/tdle/priors.json`），每条记录自带 `fetched_at` 与 `ttl_days`（建议 7–14 天）并限定公开评测基准与官方文档来源 URL。
  - **防 Prompt 注入红线**：先验缓存只允许保存结构化分值、时间戳与来源 URL，**严禁存入自由提示词文本或可执行命令片段**。未过期时 0ms 直读本地缓存；过期时优先沿用旧缓存兜底并异步刷新，不阻塞主任务。
- **冷热融合（本机实绩自动接管外部先验）**：
  - 结合 [`retro`](../../retro/SKILL.md) 与对等调用记录的本机实绩（CI/测试一次绿率、**用户摩擦度 / 返工纠偏次数**、稳定性与耗时），随样本量 $n$ 增长按 $w_n = n / (n + 5)$ 从外部先验平滑过渡到本机后验；对端升级大版本后起新桶重吃最新先验，连续失败或超时自动冷却降权。
- **TOFU 首次信任与分级无感协同**：
  - **只读对等**（独立评审、根因排查、第二意见）：首次向某个新对端外送源码或产生外部计费时，向用户发起**一次**轻量授权（询问是否加入本仓/全局自动只读信任池；拒绝则静默记住，不再反复打扰）。获准后，后续同类只读任务**静默后台并发调用**，只传最小指针（路径、diff、一句话目标与输出格式），由主控回代码核实后整合结论，并在回复末留一行轻量注脚（如 `[peer: <id> · read-only · 14s]`）。
  - **隔离可写对等**：必须绑定**独立 `git worktree`**（或宿主原生隔离区），禁止两个 Harness 同时写同一工作树；主控审查 diff 并推送 PR/MR 后，按 [Branch Disposition](../../ship-workflow/references/closeout.md#branch-disposition) 核验无未推送改动即刻清理该临时 worktree。
  - **故障静默回退**：对端超时、断网或额度耗尽时，无缝回退当前宿主并如实标注，不阻断主流程（强制独立异族评审缺席时仍按 [capabilities.md](capabilities.md) 保持 `BLOCKED: independent review`）。
- **运行时自发现 3 级传输回退**：
  1. **Tier 0 · 当前宿主原生**：宿主自身支持异族模型面板或轻/重分层时优先内部完成，零跨进程开销；
  2. **Tier 1 · 标准 ACP 协议**：本机存在标准 ACP 入口/桥接且对端支持 ACP 时优先走 ACP（支持多轮会话与结构化流）；
  3. **Tier 2 · 本机非交互 CLI 兜底**：运行时探测本机 `PATH` 中的可用对端 CLI 并按其非交互接口调用；
  4. **Tier 3 · 无外部对端**：留在当前宿主并如实说明。只读模式优先启用事前硬只读隔离（拒写权限/只读沙箱），并辅以事后 Git 快照核对。

## 2. `<ssotctl> peer` 运行时命令面

跨宿主共享状态位于 `~/.config/tdle/`（可用 `TDLE_CONFIG_DIR` 覆盖，零密钥存储），由插件自带的单二进制 `ssotctl` 承接：

```sh
<ssotctl> peer discover [--refresh] [--json]                     # 自发现本机 ACP/CLI 对端并识别跳过当前宿主
<ssotctl> peer register <id> --transport acp|cli --cmd <bin>     # 登记自定义未来 Harness/ACP 工具
<ssotctl> peer priors show | set --from <priors.json>            # 查看 TTL 过期状态 / 防注入校验并原子更新先验
<ssotctl> peer trust list | grant|deny|revoke <id> --mode read-only|isolated-write [--scope global|repo]
<ssotctl> peer rank --dimension <dim> [--mode read-only] [--json] # 冷热贝叶斯算分（LivePrior -> LocalPosterior）
<ssotctl> peer run --dimension <dim> [--peer <id>] [--mode read-only|isolated-write] --cwd <dir> --prompt <text>
<ssotctl> peer feedback --peer <id> --dimension <dim> --passed-first-try=true --friction 0
<ssotctl> peer stats [--dimension <dim>] [--days <N>] [--repo-only] [--json]  # 查看本机实绩、失败归因与用户摩擦度统计
```

## 3. 兼容现有宿主模型表与 `SessionStart` 钩子

当用户显式要查看/编辑 `ssot-models.md` 或开关 `session hook`（`on` / `off`）时，沿用 `<ssotctl> setup` 原子读写：

```sh
<ssotctl> setup check
<ssotctl> setup configure-models --document /tmp/ssot-models-input.md
```

- **各宿主全局路径**（零污染用户全局指令文件）：Claude Code `${CLAUDE_CONFIG_DIR:-~/.claude}/ssot-models.md` · Codex `${CODEX_HOME:-~/.codex}/ssot-models.md` · OpenCode `${XDG_CONFIG_HOME:-~/.config}/opencode/ssot-models.md` · OMP `${OMP_AGENT_DIR:-~/.omp/agent}/ssot-models.md`。
- **探针与安全边界**：新增或变更真实模型绑定前，用不含源码与凭据的最小问候探针确认可调通；拒绝含 URL、密钥凭据、命令替换（`$(...)`）、控制字符、裸 `inherit` 或符号链接的输入；评审面板受 `review excludes`（默认 `mini, flash`）保护以防低阶模型混入。
- **开关 `SessionStart` 钩子**：写入 `session hook: off` 后各宿主自动路由提示静默退出，仅在显式调用 `/truth-mode` 或具体 TDLE skill 时按需加载；坏表时暂停模型切换并提示修复，不消费坏表。
