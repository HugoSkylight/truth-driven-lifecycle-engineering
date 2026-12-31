# Multi-Harness Dispatch & Host Configuration

零状态机、无宿主绑定的多 Harness 协作：默认留在当前宿主执行；需要异族独立评审、更强专长模型或并发分片时，**先实时 `probe` 探测本机能通的 Harness 与当前生效模型，再由主控 LLM 在可用列表中择优通过 ACP（或 CLI 兜底）调用**。

## 1. 三步无状态协作闭环

1. **先 `probe`（实时客观事实，零源码外送）**：
   - 运行 `<ssotctl> peer probe --json` 并发探测本机已安装对端的实时可用性与当前实际模型（自动跳过当前宿主自身，未登录/配置损坏的对端静默标 `ok=false`）。
   - **同家族排除看实际模型，不只看 Harness 名**：例如当前在 `antigravity` 中使用 Gemini 时，外部 `gemini` CLI 属于同家族，做独立异族评审时必须排除；`omp` / `opencode` 等多模型 Harness 也以 `probe` 实时返回的 `current_model` 为准。
2. **在可用列表中由主控 LLM 择优**：
   - `well-defined-exec`：目标与验收明确的单步执行 → 默认留在当前宿主，零跨进程开销；
   - `independent-review`：`code-review`、`council`、`interrogate` → 必须从可用列表中选**异于作者实际模型家族**的高阶模型（自动避开 `probe` 显示为 `flash` / `mini` 的低阶配置）；
   - `open-ended` / 专长分工（如前端视觉设计、复杂状态机排查、`arena` 竞标）→ 结合任务特征与宿主工具面（如原生浏览器渲染）从可用列表中选最强组合；遇到主控不熟悉的新模型名，**当场联网查阅最新公开评测基准**，同时尊重用户显式偏好。
   - **不绑死模型**：调用时默认不传 `--model`，完全交由各 Harness 使用自身配置。
3. **ACP 优先执行 + 硬护栏，撞限流即换**：
   - **传输优先级**：当前宿主原生（Tier 0）→ 标准 ACP 协议（Tier 1，支持权限拦截、流式进度与多轮会话）→ 本机非交互 CLI 兜底（Tier 2）。
   - **TOFU 预授权与分级隔离**：
     - **只读对等**（独立评审、根因排查、第二意见）：允许用户在个人配置中一次性预授权已信任的只读评审端点与仓库范围（`peer trust grant <id> --mode read-only --scope global|repo`，存于 `~/.config/tdle/`，绝不写入仓库 SSOT）；已预授权的对端不再每次中途卡交互门；未预授权且无 `--allow-once` 时显式报 `REVIEW_EGRESS_UNAUTHORIZED` 并 fail-closed，绝不静默降级为自审或换用未授权对端。事前通过 ACP `session/request_permission` 拒写或 CLI 只读沙箱强制只读，主控回代码核实结论，回复末附轻量注脚（如 `[peer: omp · gpt-6.3-astra · read-only · 14s]`）。
     - **隔离可写对等**：必须绑定**独立 `git worktree`**（禁止两个 Harness 同时写同一工作树）；主控审查 diff 并在推送 PR/MR 后按 [Branch Disposition](../../ship-workflow/references/closeout.md#branch-disposition) 清理临时 worktree。
   - **限流 / 故障无缝切换（仅限已预授权的异族备选链）**：`peer run` 返回结构化 `error_kind`（`rate_limit` | `timeout` | `auth` | `execution_error`）并保留已收到的局部输出，绝不掩盖真实错因。遇到短暂限流或超时，主控只能从个人配置已预授权且**同样满足异于作者模型族**的 `probe` 可用备选链中切换下一个对端重跑；绝不静默退化到同族/低档位模型或未授权端点（若强制独立异族评审全部不可用，仍按 [capabilities.md](capabilities.md) 保持 `BLOCKED: independent review`）。

## 2. `<ssotctl> peer` 运行时命令面

极简配置位于 `~/.config/tdle/`（`TDLE_CONFIG_DIR` 可覆盖，仅存自定义注册与 TOFU 信任，零密钥、零打分状态机）：

```sh
<ssotctl> peer discover [--refresh] [--json]                     # 扫 PATH 发现本机 ACP/CLI 对端并识别当前宿主
<ssotctl> peer probe [--timeout 15] [--refresh] [--json]         # 并发握手探测实时可用性与当前实际模型/思考档位
<ssotctl> peer register <id> --transport acp|cli --cmd <bin>     # 登记自定义未来 Harness/ACP 工具
<ssotctl> peer trust list | grant|deny|revoke <id> --mode read-only|isolated-write [--scope global|repo]
<ssotctl> peer run --peer <id> --mode read-only|isolated-write --cwd <dir> --prompt <text> [--stream] [--allow-once] [--resume <sid>]
```

## 3. 兼容现有宿主模型表与 `SessionStart` 钩子

当用户显式要查看/编辑当前宿主内部子代理的 `ssot-models.md` 或开关 `session hook`（`on` / `off`）时，沿用 `<ssotctl> setup` 原子读写：

```sh
<ssotctl> setup check
<ssotctl> setup configure-models --document /tmp/ssot-models-input.md
```

- **各宿主全局路径**（零污染用户全局指令文件）：Claude Code `${CLAUDE_CONFIG_DIR:-~/.claude}/ssot-models.md` · Codex `${CODEX_HOME:-~/.codex}/ssot-models.md` · OpenCode `${XDG_CONFIG_HOME:-~/.config}/opencode/ssot-models.md` · OMP `${OMP_AGENT_DIR:-~/.omp/agent}/ssot-models.md`。
- **探针与安全边界**：新增或变更真实模型绑定前，用不含源码与凭据的最小问候探针确认可调通；拒绝含 URL、密钥凭据、命令替换（`$(...)`）、控制字符、裸 `inherit` 或符号链接的输入；评审面板受 `review excludes`（默认 `mini, flash`）保护以防低阶模型混入。
- **开关 `SessionStart` 钩子**：写入 `session hook: off` 后各宿主自动路由提示静默退出，仅在显式调用 `/truth-mode` 或具体 TDLE skill 时按需加载；坏表时暂停模型切换并提示修复，不消费坏表。
