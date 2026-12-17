本仓库有 SSOT 文档（`docs/`），已安装 TDLE。

- 设计或契约变更、按 Plan 实施 Unit、根因未知的缺陷、性能问题、多步交付：先读 `truth-mode`（Claude Code 下为 `tdle:truth-mode`），按其路由表单跳进入对应 playbook。
- 意图已指向某个环节时直接进入对应 skill：`clarity`、`to-outcome`、`to-story`、`to-architecture`、`to-contract`、`to-design`、`to-plan`、`implement`、`unslop`、`code-review`、`ship-workflow`、`ux-acceptance`、`retro`。
- 单文件确定性小改、普通问答，以及规格与测试路径已写清的常规单仓实现，直接动手并以测试/CI 验真，不层层跳读无关 skill。
- 技能文档里的 `<tdle-skills>` 指 TDLE 的 `skills/` 目录；`<ssotctl>` 为本机插件运行时 CLI（`peer` / `retro` / `setup` / `init`，不进入任何消费仓 CI）：`PATH` 上有 `ssotctl` 时即 `ssotctl`，否则为 `node <tdle-skills>/../bin/ssotctl.mjs`（`SSOTCTL_BIN` 可覆盖）。消费仓可选 Tier 3 契约检查归独立中立 Linter `ssot-lint`。

用户指令与 `AGENTS.md` 优先。关闭本提示：运行 `truth-mode` 写入 `session hook: off`。
