# Closeout

## Contents

- Snapshot
- Unit Reconciliation
- Delivery Closeout
- Plan Closeout
- Branch Disposition
- Completion Ledger

## Snapshot

任何 closeout 结论前实时读取：

- Issue state、assignee、labels、checklist、Milestone；
- MR role、state、source、target、head SHA、pipeline、GitLab 必需审批与 merge commit；
- Parent Plan 的 Unit target 与根 MR 指针，远端 source/target branch 和 Git ancestry；
- 本地 branch、worktree、dirty state；
- 相关 gate、E2E/UAT 和当前运行结果。

把每项分为 `Auto`、`Retained by policy`、`Needs authorization`、`Design-blocked` 或
`Blocked`。未知不是通过。

## Unit Reconciliation（`Autopilot-stack`）

Unit MR 合入解析后的 target 后：

1. 核对 GitLab MR 已 merged、target 与 Parent `Delivery DAG` 行解析结果一致，且不是消费仓默认分支。确认本次 pipeline 成功、必需审批和 Unit 适用门禁通过；仅完整 US 汇合后才能运行的证明仍待根 MR 实跑。
2. 回读 target ancestry 与 Parent Plan DAG 实况（`glab mr view` / `gh pr view` + `git merge-base --is-ancestor`）。如果中间分支已清理，按 [MR 树规则](milestone-integration.md#autopilot-stack-rooted-mr-tree) 验证合入提交的祖先链。标签或评论不替代 Git 证据。
3. 核对 Unit MR 只用 `Refs`，不关闭 Parent；记录 Unit 已集成及根 MR 待办。在全部 Unit `done` 后，仍需验证每个合入提交已汇聚到根 source head。
4. 按 [Branch Disposition](#branch-disposition) 读回远端分支状态、清理合入且空闲的本地资源。仍被树中 MR 使用的分支保留。

Unit `done` 只解锁后继。不声明 `CARRIER delivered`，不关 Parent，也不发布「闭环: 已完成」。

## Delivery Closeout

Direct 或根 MR 合入消费仓默认分支后：

1. 核对 target 是消费仓默认分支。MR 已 merged，合入 head 对应的 pipeline 成功，落地提交可从消费仓默认分支到达。
2. 根 MR 另核对 Parent 的 `Root MR` 指向此 MR、source 为集成分支，并通过 `git merge-base --is-ancestor` 确认 `CARRIER delivered`。交付必须能证明合入的根 source head 包含全部 Unit merge commit，不能以消费仓默认分支事后出现这些提交替代。
3. 核对 MR 的 Issue link。只有已满足关票前置验收、授权覆盖随 merge 关票的 Issue 才能使用 `Closes`。用 `Refs` 的 Issue 不自动关闭；手工 close/reopen 和非幂等 terminal label 修改另需明确授权。
4. 重新读取 checklist；未勾选项必须分类为已完成待同步、N/A、有后续 Issue 或未完成。关闭 Delivery Plan 还须满足下节 Plan Closeout。
5. 只对本次交付已验收、确因交付而关闭的关联 Issue，按 [labels](labels.md) 的现存 label 发现规则幂等同步完成态，并在尚未发布时补发一次标准 closeout 评论。不新建 label，不将取消/重复等非交付关闭标为完成，不以 Milestone 总体绿替代单项验收。

`CARRIER delivered` 只证明 Git 集成，不证明 E2E/UAT、产品验收、部署或线上 Outcome，不独立触发关票或完成态 label。

只有交付验收、关票与完成态同步的必要检查都通过后发布：

```markdown
> *闭环: 已完成。*
```

## Plan Closeout

关闭 Delivery Plan（Parent）前，除上节 Git 合入核对外，还要满足以下两组判据。使用 `Closes` 的 MR 在 merge 前完成验收与授权核对，不能先自动关票再补验收。`CARRIER delivered` 不是此处的验收结论。

**契约落地面**

1. 若项目接入了 Tier 3 独立契约 Linter（`ssot-lint` 或消费仓等价 `make contract-check`），对 Plan `Contracts:` 列出的每份契约跑 strict 校验：`ssot-lint contract <contract paths>`（未接入则做语义人工/评审核对）；
2. 对本 Plan 认领的检查项分三步取证。静态预检：若已接入 `ssot-lint`，执行 `ssot-lint readiness --verify-implementation [--check <ID> ...] <contract paths>` 须为零违规（整份契约全部认领时省略 `--check`；`--check` 只接受 `FT-*` 与 `PBT-*`），确保认领的 FT 与 PBT 解析到真实 `path :: Symbol`（含四语言 `PBT` 静态反假绿锚点与生产类型就绪）。认领闭环：认领的 `E2E-*` 由第 1 步 `ssot-lint contract` 的 `@covers` 闭环校验，不传给 `readiness --check`。实跑：用仓库原生 runner 实跑认领的全部 `E2E/FT/PBT`，结果保留在原生 CI job 或 Ops。这是交付判据，不接受延后：Plan 发布时它们理应尚未实现，Plan 关闭时它们必须已实现；
3. 环境受限跑不了的（Windows-only、宿主验收、外部依赖）标 `NOT_RUN` 并写明 owner、原因与真实执行计划。不算通过；有认领项为 `NOT_RUN` 就不关闭 Plan。
4. 认领的 `E2E/FT/PBT` 若被判定为做不到，那是设计缺陷而不是交付余项：按缺陷单级向上移交回 [`to-contract`](../../to-contract/SKILL.md) 删除或改写该项，通过上层语义验收后再关本票。不得把它写成「后续独立议题跟踪」。未认领（`ledger - claimed`）项不在本 Plan 判据内。

**反向引用面**

5. 读取本票的 GitLab mention 与 related links，确认没有其他开放 Plan 把本票当作承接方；
6. 若有，先与那些 Plan 的 owner 确认重新归属，再关闭本票。找一张还开着的 Issue 顶上
   不构成归属——承接方要能真正认领该契约面。

关票评论写明：跑过哪些命令、结果、`NOT_RUN` 项与原因。只写"Unit 全部 merged"不足以
支撑 Plan closeout。

## Branch Disposition

远端分支存在性必须通过 merge/删除动作后的实时 `git ls-remote --heads` 判断。MR 的删除意向
字段不是删除证据。

- 删除远端分支、force delete 本地分支、删除含未推送提交/未提交改动或与当前任务无关的本地分支/worktree 需要明确授权；缺少远端删除授权仅阻断该远端删除动作，不阻断独立的本地安全清理或交付汇报。
- **临时 worktree 清理（PR/MR 推送后即可执行，无需等待合入）**：worktree 只是本地临时沙箱，远端分支才是共享真相。只要先停掉仍持有该 worktree 的在途代理，并同时满足三项安全前提——① 无进程占用、② 工作区完全干净（零未提交改动与重要未跟踪文件）、③ 本地 `HEAD` SHA 与远端对应分支一致（零未推送独有提交）——即可在 PR/MR 提交完成后立刻对该任务 worktree 做非强制 `git worktree remove` 并执行 `git worktree prune`。后续如遇 CI 失败或评审意见，直接 `git fetch` 后从远端分支重新切出干净 worktree 修复重推。
- **本地分支回收（MR 合入后）**：本任务 MR 合入并核对合入提交在其 target 可达后，对干净且无独有提交的本地分支做非强制回收，按需 prune stale branch 缓存；受策略或授权限制时说明原因，不强制删除，也不把资源处置混同于交付。
- 仍作为树内 MR target 的父 Unit 分支不得删除；集成分支须保留到根 MR 合入。删除远端分支的授权独立于 merge 授权，提交 merge 前核对是否会随 merge 删除源分支；未经授权则保留。即使获准随根 MR 合入删除集成分支，也须从 GitLab 合入记录验证 `CARRIER delivered`。
- 消费仓默认分支 checkout 只有在干净且可以 fast-forward 时才能自动同步。

## Completion Ledger

最终交接分别报告：

```text
Issue: <state, checklist>
MR: <role, iid, merged, pipeline>
Source branch: <remote/local disposition>
Target branch: <head/merge reachability>
SSOT/Contract: <updated|verified-no-change|blocked>
Gates: <commands/results>
Git integration: integrated (Unit done) | delivered (direct or CARRIER) | pending
Delivery: complete | pending-verification | exhausted-with-design-gaps
Outcome: unverified|verified from current Ops readback
Remaining: <none|items>
```

关闭 Delivery Plan 时追加：

```text
Claimed E2E/FT/PBT: <全部解析并实跑通过|blocked>
Contract surface: <strict verify-contract 结果>
NOT_RUN: <环境受限项、owner 与执行计划|none>
Inbound references: <引用本票的开放 Plan|none>
```

L4 Delivery Plan 若因没有 runnable Unit 而结束，追加去重后的 design-gap ledger，并把 Delivery
写为 `exhausted-with-design-gaps`。不得发布 `闭环: 已完成`，不得把已完成 Unit 的局部结果
外推为 Parent Plan delivered。
