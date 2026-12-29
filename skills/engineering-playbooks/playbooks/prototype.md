# Prototype

**你负责设计决定，不负责代码。** 原型是一次性工具，真正的构建交给对应 owner。

这是唯一一个反转最小改动与验证门槛的 playbook。速度优先于打磨，严谨体现在便宜地选对设计。可以主动提出用户没要的变体，扔掉一个做法再试另一个。

1. 写清原型要裁决的分叉（布局、交互、密度，或某个行为、时序、做法）。没有待裁决的分叉就不做原型，改走 [implement](../../implement/SKILL.md)。
2. 设计空间开放时先搜集先例，让用户挑方向再动手。方向已定就跳过。
3. 在仓库外的 `/tmp/<slug>` 构建草稿。视觉问题用能渲染想法的最轻技术栈，行为或时序问题用最小脚本。不用生产框架，不写测试，不抽象。
4. 比较多个候选时放进一个切换器，每个变体都有标签（[exhaust-the-design-space](../../engineering-principles/principles/exhaust-the-design-space.md)）。
5. 在匹配表面验证。视觉问题给每个变体截图并驱动交互，行为问题记录时序或输出。观察就是这里的测试。
6. 探索期草稿不直接提交，也不作为 L4 设计、`E2E` 或系统验收证据；原型通过只回答那个具体问题。
7. 给出候选、取舍与推荐。产出是决定加一次性草稿；若需保留为产品界面真源，仅在下一步交由 `to-design` 升格定稿方案。
8. 方向确定后交给 owner：面向产品界面的胜出定稿方案交 [`to-design`](../../to-design/SKILL.md) 升格落仓为 L2 UX SSOT（`docs/design/UX-NN`：可渲染静态 HTML 原型与/或视觉设计图资产）并同步收敛 `DESIGN.md`；产品规则走 [`clarity`](../../clarity/SKILL.md) / [`to-story`](../../to-story/SKILL.md)，L3 架构走 [`to-architecture`](../../to-architecture/SKILL.md)（轻量合层或 L4 走 [`to-contract`](../../to-contract/SKILL.md)），实施走 [`implement`](../../implement/SKILL.md)。

**回复内容。** 探索过的变体、证据（截图或观察到的输出与时序）、取舍、推荐、草稿路径。明说原型是一次性的。
