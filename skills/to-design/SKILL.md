---
name: to-design
description: 在 L2 产品定义期与 UJ/US 并行产出并维护定稿 UX 原型（`docs/design/UX-NN`，含可渲染静态 HTML 与视觉设计图双形态），并演进由 UX 语境驱动的前端 UI 设计契约（`DESIGN.md` + CSS `:root`），以静态检查与真实渲染验证收口。不用于业务规则正文或 L3/L4 后端契约。
---

# To Design

## Goal

让每个会话和子代理基于统一的产品体验与设计系统产出一致、token 驱动、可访问的前端界面，而不是靠文字脑补或各写各的样式。`to-design` 统管两类紧密耦合的设计表面：

- **L2 UX 定稿原型（`docs/design/UX-NN-<slug>.md` + 同目录原型资产 `docs/design/UX-NN-<slug>/`）**：正式纳入 **L2 SSOT**。在产品定义期与 `to-outcome`（`UJ`）、`to-story`（`US`）**并行探索收敛、定稿分槽落盘**，唯一拥有信息架构、视图边界、空间布局、视觉层级、交互流与前端界面态。
- **UI 设计系统契约（`DESIGN.md` + CSS `:root`）**：语义方向**来自 UX 语境**（`MISSION`、`UJ` 角色与高频场景、`docs/design/UX-NN` 定稿原型与 `ux-acceptance` 体验反馈），而非从单条 `US/AC` 机械派生。两者双向收敛：首次从核心原型提炼跨页 token 与组件规范进入 `DESIGN.md` 与 CSS `:root`；后续新原型优先复用 `DESIGN.md`，仅在出现新跨页模式时反向沉淀。
- 运行时单一事实源是各前端 surface 绑定的 CSS `:root` 自定义属性文件；`docs/design/DESIGN.md`（或按前端 surface 拆分为 `docs/design/<surface>/DESIGN.md`；兼容既有前端包内 `DESIGN.md`）是它们的可校验投影，漂移由静态检查拒绝。
- 新建 UX 定稿原型时复用 [UX-PROTOTYPE.template.md](templates/UX-PROTOTYPE.template.md)；新建或迁移前端 surface 的 UI 契约时复用 [DESIGN.template.md](templates/DESIGN.template.md)，并按 [前端原生检验固化指南](references/surface-registration.md) 在该前端包内配套 `stylelint` 与同目录 token 契约单测（无需在仓库维护 `docs/.ssot.json`）。

## Boundaries

- **写面与单向归属**：视觉写面限于 `docs/design/` 定稿原型、token、样式、布局、组件外观与交互状态。业务判定规则归 `docs/user-story/`（`US-NNNN/AC-XX` / `EX-XX`），后端接口、权威状态与 L3/L4 契约交由对应 owner；`UX-NN` 单向锚定 `UJ-NN`/节点与 `US-NNNN/AC-XX〔规则名〕`，不复写规则正文，`UJ`/`US` 也不反向引用 `UX-NN`。
- **双向交叉验证（`UI/UX == US/UJ`）**：文件指针保持单向无环，语义覆盖必须双向闭合：
  1. **正向覆盖（`US/UJ → UI/UX`）**：范围内每条用户可见 `UJ-NN.SXX`、`UJ-NN.DXX` 与 `US-NNNN/AC-XX`（及关键拒绝/恢复 `EX-XX`）须由 `docs/design/UX-NN-<slug>.md` 承接视图或界面态，纯后端/外部人工项显式标 `non-ui: <原因>`，严禁静默遗漏；
  2. **反向核对（`UI/UX → US/UJ`）**：HTML 与视觉原型中的每个业务入口、操作按钮、表单提交、流程跳转与拒绝分支均须回溯至已接受的 `UJ`/`US` 锚点且文案/口径一致（纯前端体验态如 `loading`/`responsive` 除外），严禁保留无主幽灵功能；
  3. **设计系统闭合（`UX == UI`）**：原型所用 token 与组件须闭合于 `docs/design/DESIGN.md`（或 surface 绑定 `DESIGN.md`）与 CSS `:root`。
- **探索草稿与定稿 SSOT 分离**：探索期多方案抛弃式草稿仍在仓外 `/tmp/<slug>` 进行（见 [`prototype`](../engineering-playbooks/playbooks/prototype.md)），不直接提交；仅评审定稿的胜出原型升格落仓 `docs/design/UX-NN-<slug>/`。历史版本由 Git 保留，仓内不堆 `v1`/`v2`/`final` 过程文件。
- **双形态原型载体（按需共存）**：
  1. **可渲染静态 HTML 原型**（`*.html`）：纯文本可 Git diff，零生产框架/后端依赖，优先复用对应 surface 的 CSS `:root` token，浏览器可直接打开评审与对照 [`visual-parity`](../engineering-playbooks/playbooks/visual-parity.md)；
  2. **定稿视觉设计图资产**（`.png` / `.webp` / `.svg` 等导出切片或可预览包）：可附 Figma / Stitch 只读参考链接，但仓内须保留可离线查看的快照或静态 HTML，防止外部链接失效导致 SSOT 断链。
- `DESIGN.md` 契约形状固定：frontmatter 恰好 7 个键 `name`、`description`、`colors`、`typography`、`rounded`、`spacing`、`components`；正文 H2 按固定顺序 `Overview`、`Colors`、`Typography`、`Layout`、`Elevation & Depth`、`Shapes`、`Components`、`Do's and Don'ts`。
- `typography` 按角色组织（如 `title`、`body`、`label`、`mono`），角色属性闭集为 `fontFamily`、`fontSize`、`fontWeight`、`lineHeight`、`letterSpacing`、`fontFeature`、`fontVariation`；`components` 属性闭集严格遵循官方 8 键：`backgroundColor`、`textColor`、`typography`、`rounded`、`padding`、`size`、`height`、`width`，组件值通过 `{colors.*}`、`{typography.*}`、`{rounded.*}`、`{spacing.*}` 引用原语（原语之间互不引用），边框、阴影与焦点环归入正文 `Elevation & Depth`、`Shapes` 与 `Components`。
- 间距为 4px 网格；文本对比度不低于 4.5:1；不新增原始颜色、渐变、多层阴影与非 4px 倍数的任意像素间距（`1px` 边线例外）。
- 浏览器验证优先使用目标路径最近 `AGENTS.md` 登记的前端诊断/审计入口在真实渲染页面执行几何检查。

## Workflow: scan & evolve

1. **确定 surface 与 UX 语境**：读取目标目录最近的 `AGENTS.md`、关联 `MISSION`/`UJ`（及并行演进中的 `US`）、已有 `docs/design/UX-NN` 原型与对应 `DESIGN.md`；先扫描目标目录已有 token、组件与同类实现并复用，不另起第二套约定。
2. **并行收敛与定稿升格 L2 UX 原型**：涉及新页面、信息架构或交互流变更时，可先在 `/tmp/<slug>` 按 [`prototype`](../engineering-playbooks/playbooks/prototype.md) 探索多方案分叉，暴露隐含 `UJ` 分支与 `US` 边界态；定稿后将胜出方案升格落仓为 `docs/design/UX-NN-<slug>.md` 与同目录 HTML / 视觉资产，补齐 `default` / `loading` / `empty` / `error` / `forbidden` / `partial-data` / responsive 视图覆盖，并完成 **`UI/UX ↔ US/UJ` 双向交叉验证**（发现缺规则/缺分支单级移交 `to-outcome`/`to-story`，发现无主幽灵按钮或口径冲突则裁剪或对齐上游）。
3. **双向收敛 CSS `:root` 与 `DESIGN.md`**：从核心 UX 语境与定稿原型提炼（或按需求增量新增）跨页视觉值时，先在绑定的 CSS `:root` 增加自定义属性，再在 `DESIGN.md` 的 frontmatter 同步等值，最后在组件与后续原型里复用；颜色可写 `#hex`、`rgb()`、Shadcn HSL 通道或 `oklch()`，校验按 sRGB 通道误差不超过 2、圆角误差不超过 0.5px 比较。改动 `DESIGN.md` 时同步更新对应 H2 说明与 `Do's and Don'ts`；组件条目只用闭集属性并保证前景背景对比度。
4. **实现 UI**：对齐 `docs/design/UX-NN` 原型骨架与 `DESIGN.md` token，保留 loading、empty、error、forbidden、partial-data 状态；控件语义化、键盘可达、焦点可见。涉及组件选型、布局/排版/表单细节或去 AI 味自查时单跳读取 [UI Checklist & Component Usage](references/ui-checklist-and-usage.md)；涉及图标规范、渐进披露、多级菜单状态机或动效精修时单跳读取 [Interaction & Motion Invariants](references/interaction-and-motion.md)。
5. **运行静态、原型与真实渲染检查**（见 Verification），发现错位、溢出、重叠或与定稿原型偏离时当场修复。

## Verification

1. **静态与锚点机械检查**（优先运行项目原生测试或 `make design-check`，详见 [前端原生检验固化指南](references/surface-registration.md)）：
   - 前端包内同目录 token 契约单测（随 `pnpm test` / `vitest` 或 `node --test` 运行）：校验 `DESIGN.md` 7 键结构、`{category.key}` 引用闭合、4px 网格、WCAG 4.5:1 对比度以及与 CSS `:root` 的零漂移对齐；
   - `stylelint` 或项目增量样式检查：拦截组件源码新增的原始色值、渐变、多层阴影与离网像素间距；
   - 当仓库维护 `docs/design/` 原型时：核对 `UX-NN-<slug>.md` 引用的 `UJ-NN`、`US-NNNN/AC-XX` 与 `DESIGN.md` 路径真实可达、同目录 HTML/视觉资产存在非空且不含外链唯一真源（若接入 Tier 3 `ssot-lint ac-titles`，同步校验 `US-NNNN/AC-XX〔规则名〕` 零漂移）。
2. **双向交叉验证（`UI/UX == US/UJ`）**：正向核对范围内用户可见 `UJ`/`US` 均已承接或显式标 `non-ui`（零静默遗漏）；反向核对原型业务入口/按钮/分支均有上游 `UJ`/`US` 锚点且口径一致（零幽灵功能）；核对原型所用 token/组件闭合于 `DESIGN.md`。
3. **真实渲染与原型对照**：读取并在目标页面真实浏览器上下文执行 [scripts/check-geometry.js](scripts/check-geometry.js)，返回值必须为空数组 `[]`（有意的省略号截断元素标记 `data-allow-overflow`）；必要时按 [`visual-parity`](../engineering-playbooks/playbooks/visual-parity.md) 与定稿原型做渲染对照。

完成结论须同时给出静态检查的实际输出、双向交叉验证与原型锚点核对结果（如适用）、几何检查返回值，以及覆盖的页面与状态；未验证的页面或状态如实列出。
