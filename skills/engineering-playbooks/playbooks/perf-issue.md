# Perf issue

**你负责测量故事。** 每个修复都绑定一次测量，不用读源码代替测量。

1. 在匹配表面采集基线 trace。基线与之后每个数字都按 [benchmark-checklist](../../truth-mode/workflows/benchmark-checklist.md) 审核，并按 [explain-the-number](../../engineering-principles/principles/explain-the-number.md) 说清数字从哪来。
2. 结合真实源码与运行机制提出假设。没实际跑过就不声称性能上限。
3. 按性能七诀从便宜到贵逐条尝试，前一条达标就停：
   1. `不做`。结果没人用的工作直接停掉，而不是让它变便宜。
   2. `不重做`。
   3. `少做`。
   4. `延后做`。
   5. `空闲做`。
   6. `并发做`。
   7. `更便宜地做`。
4. 从 trace 规划修复。跨函数边界先对齐调用方接口与类型边界。实现派给 `ssot-models.md` 中 `perf-issue` 角色绑定的模型，你审 diff。每次尝试先验证再试下一次（[sequence-verifiable-units](../../engineering-principles/principles/sequence-verifiable-units.md)）。
5. 采集修复后 trace，把前后产物解析后对比（JSON 导入 sqlite 再 diff）。“不确定”或换了表面不算通过，要标出来。
6. `Then Make it Right`。按 [unslop (code)](../../unslop/references/code.md) 自检，按[变更验证](../../implement/references/validation.md)运行改动面需要的注释、层序、质量与变异门禁，再做独立 [code-review](../../code-review/SKILL.md)，命中条件时做有界增量复审。
7. 在 MR 正文引用测量结果。已授权时走 [ship-workflow](../../ship-workflow/SKILL.md)。

持续对着一个指标改进，而不是一次性修复时，改用 [hillclimb](hillclimb.md)。

**回复内容。** 基线数字、修复后数字、差值、产物路径。
