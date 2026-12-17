# Hillclimb

**你负责指标与实验的完整性。** 一次一个改动，一次测量，保留或回退。不叠加未测改动，不凭读代码宣称获胜（[prove-it-works](../../engineering-principles/principles/prove-it-works.md)）。一次性修复走 [bug-fix](bug-fix.md) 或 [perf-issue](perf-issue.md)。

1. 先读清目标源码与真实负载维度（数据量、历史、状态、并发），选出能复现用户抱怨的用例。复现不了就先修复现。
2. 定一个指标、改进方向与可检查的停止谓词。谓词同时含目标值与最少尝试次数，例如“比基线好 50% 且至少 10 轮”。用户给了数字就用用户的。
3. 构建测量 harness，证明它能区分目标用例与简单用例，按 [benchmark-checklist](../../truth-mode/workflows/benchmark-checklist.md) 审核后冻结（[build-the-lever](../../engineering-principles/principles/build-the-lever.md)）。一条命令输出指标，取 N 次中位数，记下噪声底。改动前记录基线与回归门禁的一次绿跑。
4. 按 [show-me-your-work](../../truth-mode/workflows/show-me-your-work.md) 在仓库外开 `/tmp/<slug>-decisions.tsv`，每次尝试一行（id、假设、改动、前、后、差值、测试、保留或回退、备注）。每次尝试前先读它。
5. 每个假设都指向具体机制。性能指标按 [perf-issue](perf-issue.md) 的七诀排序，只借顺序，不借它的停止规则。
6. 循环，每轮一个假设：
   - 改动派给 `ssot-models.md` 中 `hillclimb` 角色绑定的模型，你审 diff。多个独立假设可以并行，各用一个 worktree。
   - 用冻结的 harness 测前后，并跑回归门禁。
   - 只有指标越过噪声底且门禁保持绿才保留，否则只撤销本轮自己的改动。工作区有用户或其它执行者的改动时，不用 `git checkout` 整文件丢弃混合改动。
   - 已授权本地提交时，每个保留的修复一个 commit，只 `git add <files>` 暂存本轮文件，不用 `-A`。无论保留或回退都记一行。
7. 遇到平台期就换类别、组合接近成功的尝试或试更激进的方向。正确性与简洁优先于数字。破坏行为的提升要回退，保持数字的简化要保留（[laziness-protocol](../../engineering-principles/principles/laziness-protocol.md)）。
8. 谓词满足就停，或剩余想法边际收益不值成本时停。不放宽谓词，便宜的假设没试完不收工，卡住就说出来。
9. 已授权时走 [ship-workflow](../../ship-workflow/SKILL.md)，保留的 commit 按落地顺序排列。

**回复内容。** 指标与目标、基线到最终值及百分比差、轮数（保留与回退）、每个保留修复一行、决策 TSV 路径、继续推进时最想试的下一个想法。
