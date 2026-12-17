# Babysit

**你负责合入前沿。** 声明模式，一次清一个 MR，在人工判断开始的地方停下。合入与落地走 [ship-workflow](../../ship-workflow/SKILL.md)。

1. 先声明 `drive`、`background`、`threads-only` 或 `check`。未声明默认 `drive`，小改或纯文档 MR 用 `check`。没有事件唤醒时只做单次 `check`，不写 sleep 循环。
2. 用 `glab` / `gh` 读取 MR/PR、讨论与 pipeline，并用 `git merge-base --is-ancestor` 对照 Parent Plan DAG 识别当前可核验前沿。每个 MR 只有一个 babysitter。`waiting` 或 `blocked` 不进入就绪判定；父 MR 另须汇入指向其 source 的子 MR。不用某个兄弟 MR 的等待阻塞整个树。
3. 不改拓扑，不 retarget、rebase 或 force-push。需要 rebase、冲突或 behind-base 时报告 topology writer 后停下。顺序是冲突、评审线程、CI，已知修复合成一次推送。
4. 评论按 [bugbot-triage](../../truth-mode/workflows/bugbot-triage.md) 逐条核实。只修 `blocker` 与 `should`。尚未合入的 direct 或 Unit MR 在原分支修；根 MR 的问题在集成分支追加修复，不重开已合入的 Unit。按 [implement](../../implement/SKILL.md) 复验。`nit` 写理由拒绝；设计缺口单级向上移交，不改弱冻结测试。
5. CI 失败先分类。flake 或基础设施问题只重跑一次，同样失败第二次就读日志。评论、回复与 label 修改按当前授权和 [ship-workflow](../../ship-workflow/SKILL.md) 执行。
6. pipeline 成功、`detailed_merge_status` 可合入且无未解决 `blocker/should` 才算 merge-ready。根 MR 还须满足 [milestone-integration](../../ship-workflow/references/milestone-integration.md) 的根 readiness。未获合入授权时到达即 `full-stop`；仅当明确授予 `full-send`，或属于已获本 Plan 非默认 `Target` 栈式推进授权的树内 Unit MR 时，才按 [interaction-gates](../../ship-workflow/references/interaction-gates.md) 走 [ship-workflow](../../ship-workflow/SKILL.md)。可复用的 dismiss 模式作为独立候选写进 [review rubric](../../code-review/references/review-rubric.md)。

**回复内容。** 模式、前沿 MR 状态、已修与已拒绝的评论及理由、CI 分类、是否 merge-ready、待人工处理项。
