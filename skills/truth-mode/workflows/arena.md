# Arena（多候选同题竞标与嫁接）

对同一非平凡设计或代码任务并发派发 N 个独立候选，经异族交叉盲评后选定最佳底座，再把落选候选的局部亮点手工融入底座。

开跑前先按 Frame、Fan out、Cross-judge、Pick、Graft、Verify 六阶段建立任务清单。

## 执行阶段

1. **Frame（定统一契约与评分尺）。** 所有候选接收完全相同的任务说明：
   - 写明每个候选需要交付的具体产物形态。
   - 针对当前任务提炼 3 到 6 条可打分准则，仅主控与裁判在选底座时使用，绝不透露给候选。
   - 从 `ssot-models.md` 的 `arena` 面板角色取参赛模型（详见 [能力适配](../references/capabilities.md)，跨接收方外送前须满足 [interaction-gates](../../ship-workflow/references/interaction-gates.md)）。
   - 按 [separate-before-serializing-shared-state](../../engineering-principles/principles/separate-before-serializing-shared-state.md) 为每个候选分配独立 `/tmp` worktree 或 `/tmp/arena-<slug>/candidate-<n>/` 目录。
2. **Fan out（单轮并发生成）。** 同一轮后台启动全部 N 个候选，传入任务说明、共享背景文件指针及各自独立输出路径，要求同时产出目标产物及简短备选取舍说明。个别候选未返回时按 `N-1` 继续并记录缺席。
3. **Cross-judge（异族模型盲评）。** 全部候选完成后，从不同于主会话模型家族的 `arena` 或 `review` 绑定中派发 1 个只读裁判按准则逐项打分；无异族模型可用时跳过并在最终说明中如实披露。
4. **Pick（逐项比选底座）。** 主控完整通读每个候选产物并按准则逐项打分，不凭笼统观感拍板，再与交叉裁判比对分歧。优先选未来维护者最易扩展且不破坏不变量的底座；难分高下时按 [laziness-protocol](../../engineering-principles/principles/laziness-protocol.md) 取边界更干净、接口更小的方案。
5. **Graft（按第一性手工嫁接）。** 复盘每个落选候选，仅挑 1 到 2 处真正占优的局部机制，按 [redesign-from-first-principles](../../engineering-principles/principles/redesign-from-first-principles.md) 手工重塑进底座统一心智模型，严禁生搬硬拼。多候选自然收敛则直接采用共识方案；彻底发散说明 Frame 约束不足，重定契约重跑而非折中拼凑。
6. **Verify（实跑验真）。** 按 [prove-it-works](../../engineering-principles/principles/prove-it-works.md) 在真实表面验证合成产物；暴露出漏检缺陷时退回 Graft 或重做 Frame，绝不粉饰。

## 交付产物

交付单份合成产物，并附简明合成记录，写清所选底座与理由、交叉盲评结论（或跳过原因）、每处嫁接及其来源候选、被淘汰方案与原因、收敛或缺席情况及验证结果。
