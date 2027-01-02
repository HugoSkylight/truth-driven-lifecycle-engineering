---
name: to-design
description: 在 L2 产品定义期与 UJ/US 并行产出并维护定稿 UX 原型（`docs/design/UX-NN`，含可渲染静态 HTML 与视觉设计图双形态），并演进由 UX 语境驱动的前端 UI 设计契约（`DESIGN.md` + CSS `:root`），以静态检查与真实渲染验证收口。不用于业务规则正文或 L3/L4 后端契约。
---

# To Design

统管两类耦合表面，使界面 token 驱动且可访问。

- **L2 UX 定稿原型**（`docs/design/UX-NN-<slug>.md` + `docs/design/UX-NN-<slug>/`）：L2 SSOT。与 `UJ`/`US` **并行探索收敛、定稿分槽落盘**。唯一拥有信息架构、视图边界、布局、视觉层级、交互流与界面态。
- **UI 设计系统契约**（`DESIGN.md` + CSS `:root`）：语义方向**来自 UX 语境**（`MISSION`、`UJ`、`docs/design/UX-NN`、`ux-acceptance`），**而非从单条 `US/AC` 机械派生**。首次从核心原型提炼跨页 token；后续优先复用，仅新跨页模式反向沉淀。
- 运行时真源是 surface 绑定的 CSS `:root`。`docs/design/DESIGN.md`（或 `docs/design/<surface>/DESIGN.md`；兼容包内 `DESIGN.md`）是可校验投影。
- 模板：[UX-PROTOTYPE.template.md](templates/UX-PROTOTYPE.template.md)、[DESIGN.template.md](templates/DESIGN.template.md)。检验固化见 [surface-registration.md](references/surface-registration.md)（`stylelint` + 同目录 token 单测；无需 `docs/.ssot.json`）。

## Boundaries

- 视觉写面限于 `docs/design/`。业务判定归 `US-NNNN/AC-XX` / `EX-XX`；后端与 L3/L4 交对应 owner。`UX-NN` 单向锚定 `UJ-NN` 与 `US-NNNN/AC-XX〔规则名〕`；`UJ`/`US` 不反向引用 `UX-NN`。
- **双向交叉验证（`UI/UX == US/UJ`）**：
  1. **正向覆盖**：范围内用户可见 `UJ-NN.SXX`、`UJ-NN.DXX`、`US-NNNN/AC-XX`（及关键 `EX-XX`）须由原型承接；纯后端/外部人工项标 `non-ui: <原因>`。
  2. **反向核对**：业务入口、按钮、提交、跳转与拒绝分支须回溯已接受 `UJ`/`US` 且口径一致（`loading`/`responsive` 等纯前端态除外）；严禁幽灵功能。
  3. **`UX == UI`**：原型 token/组件闭合于 `docs/design/DESIGN.md`（或 surface `DESIGN.md`）与 CSS `:root`。
- 探索草稿在仓外 `/tmp/<slug>`；仅定稿升格落仓。仓内不堆 `v1`/`v2`/`final`。探索方法见可选归档 [`prototype`](../engineering-playbooks/playbooks/prototype.md)（opt-in）。
- **双形态（按需共存）**：**可渲染静态 HTML 原型**（`*.html`，可 Git diff，零生产框架/后端依赖，优先复用 CSS `:root`）；**定稿视觉设计图资产**（`.png` / `.webp` / `.svg`）。可附 Figma/Stitch 只读链接，仓内须保留可离线快照或静态 HTML。
- `DESIGN.md` frontmatter 恰好 7 键：`name`、`description`、`colors`、`typography`、`rounded`、`spacing`、`components`。正文 H2 顺序：`Overview`、`Colors`、`Typography`、`Layout`、`Elevation & Depth`、`Shapes`、`Components`、`Do's and Don'ts`。
- `typography` 按角色（`title`/`body`/`label`/`mono`）；属性闭集：`fontFamily`、`fontSize`、`fontWeight`、`lineHeight`、`letterSpacing`、`fontFeature`、`fontVariation`。`components` 闭集 8 键：`backgroundColor`、`textColor`、`typography`、`rounded`、`padding`、`size`、`height`、`width`。组件值用 `{colors.*}`/`{typography.*}`/`{rounded.*}`/`{spacing.*}` 引用原语（原语互不引用）。
- 4px 网格；对比度 ≥ 4.5:1；不新增原始色、渐变、多层阴影与非 4px 间距（`1px` 边线例外）。颜色可用 `#hex`/`rgb()`/HSL/`oklch()`；sRGB 通道误差 ≤ 2，圆角误差 ≤ 0.5px。

## Workflow

1. 读最近 `AGENTS.md`、`MISSION`/`UJ`/`US`、已有 `UX-NN` 与 `DESIGN.md`；复用已有 token/组件。
2. 新页面或交互流：可先 `/tmp/<slug>` 探索；定稿升格并覆盖 `default`/`loading`/`empty`/`error`/`forbidden`/`partial-data`/responsive，完成 `UI/UX ↔ US/UJ`。缺规则/分支单级移交 `to-outcome`/`to-story`。
3. 新跨页视觉值：先写 CSS `:root`，再同步 `DESIGN.md` frontmatter，再复用。改 `DESIGN.md` 时同步对应 H2 与 `Do's and Don'ts`。
4. 实现 UI 对齐原型骨架与 token，保留 loading/empty/error/forbidden/partial-data；语义化、键盘可达、焦点可见。组件/布局细节单跳 [ui-checklist-and-usage.md](references/ui-checklist-and-usage.md)；图标/披露/菜单/动效单跳 [interaction-and-motion.md](references/interaction-and-motion.md)。
5. 浏览器验证优先用最近 `AGENTS.md` 登记的前端诊断入口，在真实渲染页做几何检查。

## Verification

机械核对交给 `alint` + `ctl gate` / `ssot-lint`（及 `make design-check`、token 单测、`stylelint`；未接入报 `NOT_RUN`）。Tier 3 `ssot-lint ac-titles` 时校验 `US-NNNN/AC-XX〔规则名〕` 零漂移。

- `UX-NN` 引用的 `UJ-NN`、`US-NNNN/AC-XX`、`DESIGN.md` 可达；同目录 HTML/视觉资产非空且非外链唯一真源。
- 双向交叉验证与 `DESIGN.md` 闭合。
- 真实渲染执行 [scripts/check-geometry.js](scripts/check-geometry.js)，返回 `[]`（有意截断标 `data-allow-overflow`）。渲染对照见可选归档 [`visual-parity`](../engineering-playbooks/playbooks/visual-parity.md)（opt-in）。
- 完成结论给出实际输出、覆盖页面与状态；未验证项如实列出。
