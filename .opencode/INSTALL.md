# 安装 Truth-Driven Lifecycle Engineering (TDLE)（OpenCode）

## 前提

- 已安装 [OpenCode](https://opencode.ai)
- 已安装 Node.js 18+（`bin/ssotctl.mjs` 启动器使用全局 `fetch` 下载并校验二进制；全部校验命令不依赖 Python）
- 仅在运行保留脚本时需要 Python 3.9+（`ux-acceptance` 审计与报告脚本、`ship-workflow` `issue-desc-edit.py`）；不运行这些脚本无需安装

## 安装

```bash
REF=main
TDLE_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/opencode/plugins/tdle"
rm -rf "$TDLE_DIR"
git clone --depth 1 --branch "$REF" https://github.com/HugoSkylight/truth-driven-lifecycle-engineering.git "$TDLE_DIR"
opencode plugin "$TDLE_DIR" --global --force
```

## 更新

```bash
TDLE_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/opencode/plugins/tdle"
git -C "$TDLE_DIR" fetch --depth=1 origin main
git -C "$TDLE_DIR" checkout --force FETCH_HEAD
opencode plugin "$TDLE_DIR" --global --force
```

## 验证

在 OpenCode 会话中通过 `skill` 工具确认可加载 `truth-mode`、`clarity`、`to-contract` 等技能。
