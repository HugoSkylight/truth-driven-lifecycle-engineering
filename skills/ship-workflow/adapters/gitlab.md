# GitLab Adapter（`glab`）

适用于代码托管与/或任务追踪在 GitLab 的项目。

## 就绪检查与安装引导

- 检查认证：`glab auth status`（未安装时征得用户同意后引导安装：macOS `brew install glab` / Windows `winget install GLab.GLab`，安装后运行 `glab auth login`）。
- 未认证或离线时，只输出精确 `glab` 命令，绝不假装远端已更新。

## 过程协同参考（按需读取）

- **认领与建分支**：[claim.md](../references/claim.md)（非平凡交付必有原子 Issue，commit 包含 `Refs #<iid>`）
- **提交与 MR 正文**：[submit.md](../references/submit.md)（挂载 assignee、labels、reviewer、Milestone；写后 read-back source/target/head/pipeline/merge status）
- **标签与远端写入**：[labels.md](../references/labels.md)
- **进度与描述局部更新**：[progress.md](../references/progress.md)（安全增量改写 Issue 描述使用 `python3 <tdle-skills>/ship-workflow/scripts/issue-desc-edit.py`）
- **分支拓扑与 MR 树**：[milestone-integration.md](../references/milestone-integration.md)（多 Unit 计划通过 `glab issue view`、`glab mr view` 与 `git merge-base --is-ancestor` 实时核对 live frontier）
- **收尾与对账**：[closeout.md](../references/closeout.md)
- **语言约定**：Issue、MR 与评论默认中文；`Refs`、`Closes` 与 Conventional Commit type 保持英文。若消费仓另有受保护发布分支约定，按消费仓近端指引执行。
