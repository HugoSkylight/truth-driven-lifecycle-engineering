# 前端原生检验固化指南（零外部插件依赖）

前端 `DESIGN.md` 契约与 CSS `:root` token 对齐**不再依赖 `docs/.ssot.json` 或外部插件 CLI**，直接固化进前端包自身的原生测试与 Lint 链路：

1. **样式红线交给 `stylelint`（或前端原生 Lint）**：
   - 禁止在组件源码中手写原始 `#hex` / `rgb()` / `hsl()` / `oklch()`、渐变（`linear-gradient` / `bg-gradient-to-*`）或非 4px 倍数任意像素间距；
   - 将 CSS token 定义文件（如 `src/styles/theme.css`）排除在原始色值红线之外。
2. **`DESIGN.md` ↔ CSS `:root` 对齐交给同目录原生单测**（如 `src/styles/design-tokens.test.ts` 或零依赖 `node --test` 脚本）：
   - 校验 frontmatter 7 键（`name`、`description`、`colors`、`typography`、`rounded`、`spacing`、`components`）与 8 个标准 H2 章节；
   - 解析对应 CSS 文件 `:root` 块，核对每个颜色 token（允许 sRGB 通道误差 ≤ 2）与圆角 token（误差 ≤ 0.5px）；
   - 校验 `spacing` 满足 4px 网格，且每个同时声明 `backgroundColor` 与 `textColor` 的组件对比度 ≥ 4.5:1；
   - **正反例自证**：测试套件同时包含合法正例（必 pass）与漂移色值/离网间距/低对比度反例（必 fail）。
3. **接入 CI**：单测直接随前端 `pnpm test` / `npm test` 或仓库 `make design-check` 自动执行，无需跨仓下载任何外部工具。
