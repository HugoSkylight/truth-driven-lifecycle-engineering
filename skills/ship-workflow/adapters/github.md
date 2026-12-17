# GitHub Adapter（`gh`）

适用于代码托管与/或任务追踪在 GitHub 的项目。

## 就绪检查与安装引导

- 检查认证：`gh auth status`（未安装时征得用户同意后引导安装：macOS `brew install gh` / Windows `winget install GitHub.cli`，安装后运行 `gh auth login`）。
- 未认证或离线时，只输出精确 `gh` 命令，绝不假装远端已更新。

## 映射规则

- **认领与关联**：若同时使用 GitHub Issues，提交前认领对应 Issue（`gh issue edit <n> --add-assignee @me`）；commit 与 PR 正文按交付粒度写 `Refs #<n>` 或 `Closes #<n>`。若使用外部任务系统，同时读取 [external-tracker.md](external-tracker.md)。
- **PR 创建与正文**：使用 `gh pr create --base <target> --head <branch>`，未就绪可加 `--draft`；正文采用精简结构（问题与为什么、改动边界与风险、三层 Proof 验证证据、未运行项说明）。
- **写后 Read-back 与 CI 看护**：创建或推送后执行 `gh pr view <n> --json state,baseRefName,headRefOid,mergeable,statusCheckRollup` 与 `gh pr checks <n>` 回读真实状态，默认到达 **merge-ready 即停步**。
- **授权合入**：取得针对具体 PR 号、base 分支与 verified head SHA 的明确授权后，按仓库策略执行 `gh pr merge <n>`（栈式树内中间 PR 不 squash），随后回读 base 分支祖先可达性。
- **多 Unit DAG 说明**：`<ssotctl> plan frontier` 当前仅内置 GitLab 远端查询；GitHub 项目的栈式 PR 依赖与合入状态暂通过 `gh pr view` 与 `git merge-base --is-ancestor` 核对。
