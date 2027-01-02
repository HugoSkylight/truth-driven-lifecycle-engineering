本仓库有 SSOT 文档（`docs/`），已安装 TDLE。

- 默认热路径：先读 `truth-mode`（Claude Code 下为 `tdle:truth-mode`）。按其 MUST-DO / FORBID 静默开工；仅在跨模块边界、不可逆/破坏性操作、架构或契约变更、或命中 `high_risk_paths` 时升级到 L1–L4。
- 意图已指向某个环节时直接进入对应核心 skill：`clarity`、`to-outcome`、`to-story`、`to-architecture`、`to-contract`、`to-design`、`to-plan`、`implement`、`unslop`、`code-review`、`ship-workflow`、`ux-acceptance`、`retro`。
- `engineering-playbooks` 与 `engineering-principles` 是 opt-in 归档，默认路由不推送、不预读。仅当用户点名，或要把反复出现的散文规则晋升进 `alint` 时再打开对应 `ARCHIVE.md`。
- 单文件确定性小改、普通问答、一次性脚本与无 git 目录的轻量改动，直接动手并以测试/CI 或本地命令验真，不层层跳读无关 skill。
- 技能文档里的 `<tdle-skills>` 指 TDLE 的 `skills/` 目录；`<ssotctl>` 为本机插件运行时 CLI（`peer` / `retro` / `setup` / `init`，不进入任何消费仓 CI）：`PATH` 上有 `ssotctl` 时即 `ssotctl`，否则为 `node <tdle-skills>/../bin/ssotctl.mjs`（`SSOTCTL_BIN` 可覆盖）。消费仓可选 Tier 3 契约检查归独立中立 Linter `ssot-lint`。文档与 Slop 预筛可选用外部 CLI `alint --dirty`（只认退出码，不绑内部 API）。

用户指令与 `AGENTS.md` 优先。关闭本提示：运行 `truth-mode` 写入 `session hook: off`。
