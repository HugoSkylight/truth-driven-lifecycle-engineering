# Bug fix

**你负责这个缺陷从复现到收口。** 每一行交付代码都追溯到运行时证据。“可能有帮助”的兜底只是假设，不交付。证据推翻假设时，撤回它带来的改动。

1. 读 [implement](../../implement/SKILL.md) 与[变更验证](../../implement/references/validation.md)。用户已报告的现象按事实接收，不为复核它重复执行有副作用的步骤；**但若附带了根因猜想，先不先入为主采信**——从一手报错、日志与代码独立复述实际现象与问题边界，再把猜想当作待证伪假设之一，防顺着猜想漏掉真根因。
2. 在匹配的表面亲自复现。直接复现不了时合成触发条件、收紧条件或加观测，直到它出现。只有说明控制面确实够不到目标时才请用户复现。
3. 二分排查根因。先梳理受影响子系统并查 Git/Issue 回归历史，列出候选假设。每轮取最能缩小问题空间的切分，拿运行时证据排除。状态不清就加日志或观测，不猜。
4. 用户只要求定位根因时，交付根因与修复方向后停止，不改代码。证据排除用户要求的改法时停下说明。
5. 根因落在已接受的 L4 Contract 或 `E2E/FT/PBT` 账本本身时，停止实施，单级向上移交 [to-contract](../../to-contract/SKILL.md)。
6. `First Make it Work`。在已授权 `Write surface` 内先落复现或契约测试并观察测红，再写最小根因修复收绿。把本次已验证的问题逐项绑定到可区分的回归用例，每个问题都要保留原失败信号、修复后的同一断言和对应的正常或恢复路径。修复跨函数边界时先对齐调用方接口与类型边界。实现派给 `ssot-models.md` 中 `bug-fix` 角色绑定的模型。
7. 按[变更验证](../../implement/references/validation.md)选择受影响模块的适用 Static / Behavior / Live Proof。原复现在原表面通过才算修好，目标平台或远程主机用仓库登记的环境执行器复跑；触及安全、并发、恢复、迟到结果、currentness、ordering、复杂状态机或形式化绑定时，追加对应门禁，不因 bug-fix 类型豁免。
8. `Then Make it Right`。按 [unslop (code)](../../unslop/references/code.md) 自检，按变更验证运行改动面需要的注释、层序、质量与变异门禁，再做独立 [code-review](../../code-review/SKILL.md)，命中条件时做有界增量复审。
9. 提交顺序让失败复现先于修复进入历史（[sequence-verifiable-units](../../engineering-principles/principles/sequence-verifiable-units.md)）。
10. `Practice`。已授权时走 [ship-workflow](../../ship-workflow/SKILL.md)。

**回复内容。** 坏在哪里、根因、修复、验证方式。引用决定性的失败与通过输出，裁到断言与计数。
