# Progress

## Checklist

更新 checklist 或正文任一片段一律用
`python3 <tdle-skills>/ship-workflow/scripts/issue-desc-edit.py --issue <iid> --old '<原片段>' --new '<新片段>'`：
它在写入前重读 live 正文、要求原片段恰好出现一次，只替换该片段并 read-back，其他会话同时写入的内容
不会被本地旧副本覆盖。退出码 1 表示片段缺失、重复或读回不符，重新读取正文后再决定。
不得根据本地文件存在、一次命令成功或旧评论推定任务已完成。

父看板和 Milestone 的聚合状态从子 Issue、MR、pipeline 和 gate 读取。不要在父级复制子 Issue
全过程，也不要用父级 checklist 覆盖子 Issue 的真实状态。

## Status Events

过程评论收敛为以下 **3 个关键节点**（取消每完成微小实现/文档切片或单步验证结束都发评论并 read-back 的冗余往返）：

1. **认领/开工**：成功认领 Issue 并进入实施或设计；
2. **阻塞升级**：遇到外部依赖、权限缺失或上游设计缺口进入 `blocked` / `design-blocked`；
3. **MR 就绪/闭环**：MR 创建就绪、树内 Unit MR 合入解析后的非默认目标分支，或 direct MR / MR 树根 MR 合入消费仓默认分支完成 closeout。
树内 Unit MR 合并后的标准评论：

```markdown
> *集成: !<mr-iid> 已合入 `<target-branch>`；当前为 integrated，尚未进入消费仓默认分支。*
```

此时 Issue 可以使用运行时发现到的 integrated 语义 label。若项目没有该 label，保留 review
或 doing 的最接近状态并依靠标准评论表达；不得自行创建或伪造 done 状态。

## Blocked

阻塞时说明：

- 观察到的事实；
- 缺少的输入、权限或上游裁决；
- 当前已完成状态；
- 明确未完成的下一关。

普通单目标切换到已有且按 [labels](labels.md) 配置为 `blocked` 的阻塞语义 label，写后 read-back，然后停止自动推进。上游恢复后重新
读取 Issue、MR、target branch 和 pipeline，不从旧会话结论直接继续。

L4 Delivery Plan 中的设计缺口使用 `design-blocked`，不得写成整个 Plan `blocked`。评论除上述
事实外还要列出 Contract path、冲突的 `E2E/FT/PBT`、直接依赖和受影响后继；随后 read-back、
更新 Parent Plan 的 design-gap ledger，并用 `<ssotctl> plan frontier --plan <iid>`
重新读取 live GitLab 状态与 DAG。只有没有 runnable Unit 时才停止整个 Plan Goal。

## 中断交接

会话或上下文耗尽、任务中途移交时，在停止前输出交接快照，不让下一个会话从零重新诊断。
格式复用 closeout 的 Completion Ledger，但明确剩余项：

```text
Issue: <state, checklist 剩余项>
MR: <role, iid, state, head SHA>
Source branch: <remote/local disposition>
Contract/Frozen Test: <candidate path, 冻结状态>
Gates: <已运行命令与结果, 未运行项>
阻塞/裁决: <等待中的输入、授权或 owner 裁决, 无则 none>
下一步: <明确的第一动作>
```

交接快照写进 Issue 评论或工作记录，不写入 SSOT。恢复时实时重读 Issue、MR、target 和
pipeline 后再行动，不从快照推定远端状态。
