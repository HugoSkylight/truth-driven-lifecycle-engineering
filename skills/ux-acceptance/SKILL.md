---
name: ux-acceptance
description: 功能部署到测试环境后，派 5 到 10 个 Persona 子代理在真实浏览器走查，产出分级问题、可视化报告与门禁结论，并把根因回流为修复单元。用户说体验验收、Persona 走查、多角色试用时触发；视觉 token 归 to-design，代码评审归 code-review。
---

# UX Acceptance

交付后的真实浏览器体验验收与优化：只读业务侦察 → 四维度正交合成互不知情的 Persona → 真实浏览器走查取证 → 独立汇总与可视化优化示意 → 按根因合并回流。本 Skill 只观察、报告与回流，不改代码、SSOT、`DESIGN.md` 或门禁；视觉 token 与动效契约归 [`to-design`](../to-design/SKILL.md)。

## 1. 触发时机与输入

在交付 PR/MR 到达 merge-ready 且交付 head 已部署到测试、预览沙箱或预发环境后进入（对生产环境运行需针对具体环境与账号的显式授权）。缺失交付范围、部署版本或环境 URL 时停止并询问，不猜：

| 输入 | 来源 | 缺失时 |
|---|---|---|
| 交付范围与 Story | 调用方给出的 Issue/PR/MR/Plan 认领的 `US-NNNN`（`C1 Card`、锚点、`AC-XX`/`EX-XX`，见 [`to-story`](../to-story/SKILL.md)） | 无范围则询问；无 Story 返 `no story available`（不反推） |
| 旅程与 Outcome | `UJ-NN`（见 [`to-outcome`](../to-outcome/SKILL.md)）与关联 `OC-NNNN` | 缺旅程仅用 Story 生成心流并在报告注明 |
| UX 定稿原型（可选） | `docs/design/UX-NN`（见 [`to-design`](../to-design/SKILL.md)）；**仅主控/侦察/汇总可见，严禁透传给 Persona** | 无原型则仅对照 `UJ`/`US` 与真实渲染面走查 |
| 环境、版本与门禁模式 | URL、部署 SHA/构建号、门禁模式（`preview-sandbox` / `staging-live`）、独立 Persona 账号与初始数据 | 未含交付 head 则停止；未声明模式时结合侦察明确判定 |
| 不可逆操作授权 | 对删除、支付、对外通知等动作的逐项授权 | 默认禁止，Persona 停在确认步并记录 |

## 2. 端到端流程

1. **固定版本与门禁模式**：读回部署版本确认包含交付 head，声明 `preview-sandbox` 或 `staging-live` 与前置边界；全部证据绑定该版本。
2. **业务侦察（只读）**：派 1 个全新只读子代理调查目标仓库，按 [business-profile.md](references/business-profile.md) 产出 `/tmp/<slug>-ux/business-profile.md`（仅主控可见）。
3. **动态切分名册与心流**：基于 `business-profile.md` 与 Story 范围，按 [persona-modules.md](references/persona-modules.md) 的 4 正交维度合成 **5–10 张定制卡** 写 `/tmp/<slug>-ux/roster.md`（覆盖全部 `Path` 终点与 `Rule` 决策点，任意两卡至少 2 维不同），并选配 3–5 项体验评价维度。
4. **去上帝视角与并行走查**：按 [walkthrough-record.md](references/walkthrough-record.md#派发-brief) 转写 brief（**严禁含内部架构、源码路径、`AC/EX` 原文、设计文档或其他 Persona 信息**）。按 [能力适配](../truth-mode/references/capabilities.md) 的 `swarm` 绑定（需多模态视觉；无视觉时触发下节降级守卫）为每个 Persona 派全新子代理、独立浏览器上下文与独立账号走查，落盘 `/tmp/<slug>-ux/<P-NN>/record.md`。
5. **机械审计**：运行 `python3 <tdle-skills>/ux-acceptance/scripts/audit-ux-records.py /tmp/<slug>-ux`（见 [audit-ux-records.py](scripts/audit-ux-records.py)）核验 7 字段、枚举、4 项结束输出与证据文件存在非空，再抽查无上帝视角泄露；失败或泄露的 Persona 派全新子代理重跑。
6. **独立汇总**：派 1 个全新 `review` 子代理按 [report.md](references/report.md) 产出跨角色对比表、带 `E1`–`E8`/`M1`–`M4` 标签的分表问题清单与按根因合并的修复单元；主控补齐 `US/UJ` 锚点映射。
7. **独立可视化与优化示意**：由单独阶段（严禁 Persona 承担）按 [visual-report.md](references/visual-report.md) 产出 `/tmp/<slug>-ux/visual/visual-report.json`（保留原图，优化示意优先只读临时 CSS/DOM 覆盖，其次独立 HTML/CSS 小样，严禁图像生成伪造，全量标「建议示意，未实现」）；过 `audit-ux-records.py ... --visual` 后运行 [render-ux-report.py](scripts/render-ux-report.py) 生成自包含 `report.html` 与 Markdown 摘要。
8. **门禁判定、回流与复跑**：按 [gate-and-triage.md](references/gate-and-triage.md) 执行门禁判定（`PASS`/`FAIL`/`NOT_RUN`）、按根因回流建单（按托管平台如 [`ship-workflow`](../ship-workflow/SKILL.md) 取授权），修复部署后由同一 Persona 复跑关闭。

宿主不能派发独立子代理时，无上帝视角不成立：标注 `inline fallback`，门禁记 `NOT_RUN: persona isolation`，不得宣称通过。多模型分工通过个人 `ssot-models.md` 配置，Skill 内不绑定具体模型名。

## 3. 核心硬约束

- **无上帝视角**：Persona 只使用真实用户可见表面，禁读源码、SSOT、API 文档、DevTools 网络面板与其他 Persona 记录，禁改写页面状态。
- **视觉能力守卫**：无多模态视觉能力时强制降级为截屏落盘 + 只读 DOM/文本核对，**严禁反复 `read` 图片**，报告显式注明 `NOT_RUN: visual inspection`。
- **原图保留与零新增依赖**：现状标注由原图派生不覆写原图；不为本 Skill 新增依赖；录屏转 GIF 缺 `ffmpeg` 时降级为 WebM 或帧序列并披露。
- **动效按状态变化核查**：按 12 类状态变化逐项核查（出现/消失/移动/变大小/换内容/换图标/数值跳动/按下/悬停/加载/完成/出错），以录屏或帧序列标时间点；动效精修标准见 [`to-design` 动效验收标准](../to-design/references/interaction-and-motion.md#动效验收标准)。
- **账号与过程隔离**：每 Persona 独立账号（共享账号须串行重置）；过程产物统一落 `/tmp/<slug>-ux/` 不进仓库。

## 4. 完成输出

交回部署版本、门禁模式、名册摘要、机械审计结果、门禁结论与逐条款结果、跨角色对比表、自包含 `report.html`（支持 artifact/附件的宿主直接交付）与 Markdown 摘要、按根因合并的回流单元、证据目录及全部 `NOT_RUN` 项与原因。
