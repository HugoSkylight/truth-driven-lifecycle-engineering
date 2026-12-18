---
name: to-design
description: 新增或修改前端视觉 token、布局、组件外观与交互状态，或维护消费仓库 `DESIGN.md` 设计契约时触发，用静态检查加真实渲染验证。不用于 `docs/` L1-L4 或后端契约。
---

# To Design

## Goal

让每个会话和子代理产出一致、token 驱动、可访问的前端界面，而不是各写各的样式。

- `DESIGN.md` 是前端工程治理文件，位于 `docs/` 的 L1-L4 SSOT 之外，不承载产品事实、业务规则或验收标准。
- 运行时单一事实源是各前端 surface 绑定的 CSS `:root` 自定义属性文件；`DESIGN.md` 是它们的可校验投影，漂移由静态检查拒绝。
- 新建或迁移前端 surface 时，复用 [DESIGN.template.md](templates/DESIGN.template.md)，并按 [前端原生检验固化指南](references/surface-registration.md) 在该前端包内配套 `stylelint` 与同目录 token 契约单测（无需在仓库维护 `docs/.ssot.json`）。

## Boundaries

- 视觉写面限于 token、样式、布局、组件外观和交互状态。后端接口、权威状态或 L1-L4 事实变更交由对应 owner。
- 契约形状固定：frontmatter 恰好 7 个键 `name`、`description`、`colors`、`typography`、`rounded`、`spacing`、`components`；正文 H2 按固定顺序 `Overview`、`Colors`、`Typography`、`Layout`、`Elevation & Depth`、`Shapes`、`Components`、`Do's and Don'ts`。
- `typography` 按角色组织（如 `title`、`body`、`label`、`mono`），角色属性闭集为 `fontFamily`、`fontSize`、`fontWeight`、`lineHeight`、`letterSpacing`、`fontFeature`、`fontVariation`；`components` 属性闭集严格遵循官方 8 键：`backgroundColor`、`textColor`、`typography`、`rounded`、`padding`、`size`、`height`、`width`，组件值通过 `{colors.*}`、`{typography.*}`、`{rounded.*}`、`{spacing.*}` 引用原语（原语之间互不引用），边框、阴影与焦点环归入正文 `Elevation & Depth`、`Shapes` 与 `Components`。
- 间距为 4px 网格；文本对比度不低于 4.5:1；不新增原始颜色、渐变、多层阴影与非 4px 倍数的任意像素间距（`1px` 边线例外）。
- 浏览器验证优先使用目标路径最近 `AGENTS.md` 登记的前端诊断/审计入口在真实渲染页面执行几何检查。

## Workflow: scan & evolve

1. 确定 surface，读取目标目录最近的 `AGENTS.md` 与对应 `DESIGN.md`；先扫描目标目录已有 token、组件与同类实现并复用，不另起第二套约定。
2. 需要新视觉值时，先在绑定的 CSS `:root` 增加自定义属性，再在 `DESIGN.md` 的 frontmatter 同步等值，最后在组件里引用；颜色可写 `#hex`、`rgb()`、Shadcn HSL 通道或 `oklch()`，校验按 sRGB 通道误差不超过 2、圆角误差不超过 0.5px 比较。
3. 改动 `DESIGN.md` 时同步更新对应 H2 说明与 `Do's and Don'ts`；组件条目只用闭集属性并保证前景背景对比度。
4. 实现 UI：保留 loading、empty、error、forbidden、partial-data 状态；控件语义化、键盘可达、焦点可见。涉及组件选型、布局/排版/表单细节或去 AI 味自查时单跳读取 [UI Checklist & Component Usage](references/ui-checklist-and-usage.md)；涉及图标规范、渐进披露、多级菜单状态机或动效精修时单跳读取 [Interaction & Motion Invariants](references/interaction-and-motion.md)。
5. 运行静态检查与真实渲染检查（见 Verification），发现错位、溢出或重叠当场修复。

## Verification

静态检查（优先运行项目原生测试或 `make design-check`，详见 [前端原生检验固化指南](references/surface-registration.md)）：
- 前端包内同目录 token 契约单测（随 `pnpm test` / `vitest` 或 `node --test` 运行）：校验 `DESIGN.md` 7 键结构、`{category.key}` 引用闭合、4px 网格、WCAG 4.5:1 对比度以及与 CSS `:root` 的零漂移对齐；
- `stylelint` 或项目增量样式检查：拦截组件源码新增的原始色值、渐变、多层阴影与离网像素间距。

真实渲染几何检查：读取并在目标页面真实浏览器上下文执行 [scripts/check-geometry.js](scripts/check-geometry.js)，返回值必须为空数组 `[]`（有意的省略号截断元素标记 `data-allow-overflow`）。

完成结论须同时给出静态检查的实际输出、几何检查返回值，以及覆盖的页面与状态；未验证的页面或状态如实列出。
