# Visual parity

**你负责像素级等价。** 基线就是规格，你不碰它。等价靠图像 diff 判定，不靠肉眼。

1. 迁移前先建立基线。用视觉回归 harness 截取当前组件的各个状态，对齐两套实现时同时截取目标；当仓库维护 L2 UX 定稿原型（`docs/design/UX-NN`）时，可直接将其作为视觉与交互基线。没有基线就不声称等价。这是阻塞前置，不是后续项。
2. 声明并遵守防走捷径条款。不改 harness，不篡改基线，不为让 diff 通过而重构组件。基线看起来不对时停下询问，不改它。
3. Web 页面使用真实浏览器会话。目标页面需要身份验证时，先完成环境预检与登录，再取 DOM 和截图。其他表面通过实际客户端截图做并排对比。
4. 共享基础组件作为阻塞阶段先迁移。其余一次迁移一个组件，按组件分 worktree 并行，每个组件一个 owner（[separate-before-serializing-shared-state](../../engineering-principles/principles/separate-before-serializing-shared-state.md)）。
5. 每个组件在匹配表面与基线做图像 diff 与 DOM 对比。非零 diff 就是失败，追查像素差的来源，循环到 diff 为零。
6. 差异来自基线本身的缺陷时，标为待裁决交给用户，不在本 playbook 里修。
7. 按[变更验证](../../implement/references/validation.md)运行改动面要求的检查。
8. 每个组件或每个安全批次在已授权时走 [ship-workflow](../../ship-workflow/SKILL.md)。
9. 临时截图与 diff 产物放在仓库外的 `/tmp/<slug>` 或 harness 约定目录，不把临时截图提交进仓库。

**回复内容。** 已迁移的组件、每个组件的 diff 结果、基线 harness 位置、剩余工作。
