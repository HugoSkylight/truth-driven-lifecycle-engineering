# 可视化报告与优化前后对比规范

本页定义 `ux-acceptance` 汇总之后的独立可视化阶段：把已定级问题（`UX-NN`）加工为「**现状证据 → 为什么是问题 → 优化建议与优化后示意**」的卡片式自包含 HTML 报告与 Issue/MR 评论用 Markdown 摘要。严禁另起一套编号、严重度或根因标签体系；全部字段与 [汇总报告模板](report.md)、[走查记录模板](walkthrough-record.md)、[`to-design` 动效验收标准](../../to-design/references/interaction-and-motion.md#动效验收标准) 及 [audit-ux-records.py](../scripts/audit-ux-records.py) 一一对齐。

## 1. 职责隔离与边界

- **执行时机**：在 [ux-acceptance](../SKILL.md) 第 2 节「8. 汇总」完成后，由**单独阶段**（全新子代理或主控，优先按 `ssot-models.md` 中 `design` 或具备视觉与前端能力的高阶角色绑定）执行；Persona 走查子代理保持无上帝视角、只产 `P-NN/record.md` 与原始证据，绝不产出优化稿。
- **单向隔离**：优化建议、覆盖样式与优化后素材**严禁回灌给任何 Persona**（含修复后复跑 brief）；**不影响第 4 节门禁判定**（优化示意只作改法参考，不替代真实修复）。
- **强制声明**：所有优化后素材必须明确标注 **「建议示意，未实现」**，不等于修复完成；问题与修复单元的关闭仍以真实修复部署后同一 Persona 复跑通过为准。

### 独立阶段派发 brief

```text
你是 ux-acceptance 可视化报告与优化示意制作者。输入仅限 /tmp/<slug>-ux/ 下的 roster.md、report.md 与 P-NN/ 原始记录及证据文件，以及被测预览环境 URL。

任务：
1. 保留 P-NN/ 下的全部原始截图与录屏，严禁覆写原图。
2. 为每条「阻断目标」与「明显卡顿」问题产出（体验瑕疵可选）：
   - 现状证据：静态问题用矢量标注或派生标注图指出问题区域；动效类（M1–M4）用录屏片段或逐帧截图帧序列条，标出时间点。
   - 为什么是问题：精确引用触发它的 P-NN 节点（原本预期 vs 实际发生、即时感受原话）、E1–E8 / M1–M4 标签、严重度、受影响 Persona 数与映射锚点（动效类对照 to-design 7 条动效验收标准）。
   - 优化建议：具体到文案、布局、反馈、过渡曲线与时长。
   - 优化后示意：优先在被测预览环境以只读方式临时注入 CSS/DOM 覆盖（不改源码、不提交、不写服务端数据）后截图或录屏；做不到时用独立 HTML/CSS 小样（动效用 CSS transition/animation 并兼容 prefers-reduced-motion）；确实无法示意时用 kind="unfeasible" 写明具体客观理由。严禁使用图像生成模型伪造“优化后截图”。所有优化后素材均带「建议示意，未实现」声明。
3. 写入 /tmp/<slug>-ux/visual/visual-report.json，依次运行 audit-ux-records.py --visual 与 render-ux-report.py 生成自包含 report.html 与 Markdown 摘要。
```

## 2. 现状证据制作规则

| 问题形态 | 首选形式（`before.kind`） | 制作要求 | 原图与降级规则 |
|---|---|---|---|
| 静态布局、文案、裁切、状态缺失 | `annotated_image` | 在原截图上框选、箭头或编号圆标标出问题点；推荐直接填写 `annotations` 百分比坐标由渲染器叠 SVG 矢量层（支持隐藏/显示标注与查看原图），或输出独立派生图 `annotated_file` | 原始截图 `raw_file` 必须完整保留且存在非空；若使用 `annotated_file`，路径解析后不得与 `raw_file` 相同 |
| 状态变化动效（`M1`–`M4`） | `video`（首选）或 `filmstrip` | 用宿主浏览器录屏（Playwright `recordVideo` 或 `agent-browser record start`）产出 WebM/MP4，并在 `timestamps` 标出关键时间点（如 `0.0s`、`0.4s`、`1.6s`）；或用 2 张以上带时间点与图注的逐帧截图组成帧序列条 | 若无法录屏或抽帧而被迫用 `annotated_image`，必须提供非空 `motion_fallback_reason` 说明原因 |

### 零新增依赖与 `ffmpeg` 降级

- 不为本 Skill 安装任何第三方 Python/Node 包或外部二进制。
- 录屏原生保留为 WebM/MP4（现代浏览器 `<video>` 直接内嵌播放且支持点击时间点跳转）。
- 如需输出 GIF（如 `render-ux-report.py --export-gif`），先做存在性检测（`command -v ffmpeg` / `shutil.which("ffmpeg")`）：
  - 存在时：双通调色板转换生成同目录 `.gif`（保留原 `.webm`）。
  - 缺失时：**自动降级**为 WebM 原视频或逐帧截图帧序列条（`filmstrip`），并在 `visual-report.json` 的 `tooling.ffmpeg = "missing"` 与 `tooling.degradation_note` 中写明，报告顶部横幅与 Markdown 摘要同步披露。

## 3. 优化后效果制作优先级

按以下优先级逐级采用，**严禁使用图像生成模型伪造优化后截图**：

1. **`live_override_image` / `live_override_video` / `live_override_filmstrip`（首选）**：在被测预览/测试页面上以**只读临时覆盖**（如浏览器 `eval` / DevTools 注入 `<style>` 或 DOM 节点，绝不修改仓库源码、不提交、不触发服务端写操作或不可逆动作）渲染改进后状态，再同视口截图、录屏或抽帧，与现状并排 / 滑块对比。
2. **`html_mockup`（次选）**：当环境已停服、受权限隔离或需单独演示微交互时，用轻量独立 HTML/CSS 小样（动效采用 CSS `transition`/`animation`，尊重 `prefers-reduced-motion`，对照 [`to-design` 动效验收标准](../../to-design/references/interaction-and-motion.md#动效验收标准) 的 7 条标准）通过 `html_file` 或内联 `html` 在隔离 `<iframe srcdoc>` 中演示。
3. **`unfeasible`（兜底）**：仅当改动无法通过前端只读覆盖或小样合理呈现（例如需真实上游 AI 模型画质、第三方外部支付页），写明 ≥10 字的具体客观 `reason`（禁止 `n/a` / `none` / `tbd` / `略` 等占位词）。

> **覆盖要求（由 `audit-ux-records.py --visual` 机械把关）**：每条 `阻断目标` 与 `明显卡顿` 问题必须同时具备有效 `before`、`recommendation` 与 `after`（含合法 `unfeasible` 理由）；`体验瑕疵` 项三者均可省略（若填写则同样按严格枚举校验）。

## 4. `visual-report.json` 数据契约

存放在 `/tmp/<slug>-ux/visual/visual-report.json`，路径相对该文件所在目录（或绝对路径）：

```json
{
  "schema_version": 1,
  "scope": "<交付范围>",
  "deployed_version": "<commit SHA 或构建号>",
  "environment": "<URL>",
  "gate_mode": "preview-sandbox",
  "gate_verdict": "FAIL",
  "gate_summary": "<一句门禁结论>",
  "roster_summary": "<名册摘要>",
  "account_isolation": "独立",
  "visual_inspection": "全员多模态视觉",
  "tooling": {
    "ffmpeg": "available",
    "degradation_note": ""
  },
  "gate_clauses": [
    { "clause": "名册覆盖", "result": "满足", "basis": "..." }
  ],
  "matrix": {
    "personas": ["P-01 角色简称", "P-02 角色简称"],
    "rows": [{ "feature": "US-0001", "cells": ["顺畅 / 低 (0) / 会", "—"] }]
  },
  "findings": [
    {
      "id": "UX-01",
      "title": "<一句问题描述>",
      "severity": "阻断目标",
      "root_cause_tag": "功能缺陷",
      "route_target": "implement",
      "route_note": "缺陷",
      "anchor": "US-0002/AC-02",
      "affected_personas": ["P-02", "P-04"],
      "disposal": "<交付 Issue 链接或 skip: 未授权提交>",
      "why": {
        "summary": "<为何构成体验问题>",
        "persona_refs": [
          {
            "persona": "P-04",
            "node": "06",
            "location": "<页面或区域>",
            "expected": "<原本预期>",
            "actual": "<实际发生>",
            "feeling": "困惑：「<即时感受原话>」"
          }
        ],
        "motion_criteria": []
      },
      "before": {
        "kind": "annotated_image",
        "raw_file": "../P-04/08-final-image-actions.png",
        "annotations": [
          { "type": "box", "x": 49, "y": 46, "w": 42, "h": 10, "label": "底条被右边缘裁切" }
        ],
        "caption": "<现状图注>"
      },
      "recommendation": {
        "summary": "<一句话核心改法>",
        "changes": ["文案：...", "布局：...", "反馈/动效：..."]
      },
      "after": {
        "kind": "live_override_image",
        "file": "after/UX-01-after.png",
        "caption": "<优化示意说明>",
        "disclaimer": "建议示意，未实现（关闭仍以真实修复部署后同 Persona 复跑为准）",
        "method_note": "预览页只读临时 CSS/DOM 覆盖截图"
      }
    }
  ],
  "fix_units": [
    {
      "id": "U-01",
      "priority": "必修阻断",
      "findings": ["UX-01"],
      "root_cause_tag": "功能缺陷",
      "route_target": "implement",
      "rerun_personas": "P-02、P-04 + 回归 P-05",
      "close_condition": "<关闭条件>"
    }
  ],
  "not_run": ["<前置边界与未运行项>"]
}
```

严格枚举口径（与 [audit-ux-records.py](../scripts/audit-ux-records.py) 一致）：
- `gate_mode`：`preview-sandbox` | `staging-live`
- `gate_verdict`：`PASS` | `FAIL` | `NOT_RUN`
- `severity`：`阻断目标` | `明显卡顿` | `体验瑕疵`
- `root_cause_tag`：`E1-系统代判`–`E8-自解释`、`M1-状态跳变`–`M4-闪烁抖动遮挡`、`功能缺陷`、`规则缺失`、`诚实标识缺失`、`其他`
- `route_target`：`implement` | `to-design` | `to-story`
- `before.kind`：`annotated_image` | `video` | `filmstrip`
- `after.kind`：`live_override_image` | `live_override_video` | `live_override_filmstrip` | `html_mockup` | `unfeasible`
- `tooling.ffmpeg`：`available` | `missing` | `not_needed`（为 `missing` 时 `degradation_note` 必填）
- `why.persona_refs[].feeling`：沿用 `清晰` / `困惑` / `烦躁` / `惊喜` / `放心` / `无感` + `：` + 原话

## 5. 审计、渲染与宿主交付

```sh
# 1. 审计全部 Persona 记录 + 可视化清单（含 persona/node 交叉校验与磁盘文件校验）
python3 <tdle-skills>/ux-acceptance/scripts/audit-ux-records.py /tmp/<slug>-ux --visual

# 2. 生成自包含单文件 HTML（默认内嵌 base64；大体积录屏可切 --assets relative）及 Markdown 评论摘要
python3 <tdle-skills>/ux-acceptance/scripts/render-ux-report.py \
  /tmp/<slug>-ux/visual/visual-report.json \
  --out-html /tmp/<slug>-ux/report.html \
  --out-md /tmp/<slug>-ux/report-summary.md
```

### 交付目录与宿主交付方式

全部过程与报告文件仍统一落在 `/tmp/<slug>-ux/`（不进仓库）：
- `/tmp/<slug>-ux/report.html`：自包含交互式可视化报告（离线可直接打开）
- `/tmp/<slug>-ux/report-summary.md`（或合并写入 `report.md`）：精简 Markdown 摘要，取得平台显式授权后贴入交付 Issue 或 PR/MR 评论
- `/tmp/<slug>-ux/P-NN/`：原始 Persona 记录与未修改原图/原录屏
- `/tmp/<slug>-ux/visual/`：`visual-report.json`、派生标注图、录屏/帧序列与优化后示意素材

宿主把 `report.html` 交给用户的规则：
1. **具备 artifact / 附件 / 预览面板能力的宿主**（如支持 `publish_artifact` 或文件附件上传的客户端）：直接将 `/tmp/<slug>-ux/report.html` 发布为可点击打开的 artifact 或作为附件交付给用户，同时附本地路径。
2. **纯终端 / 无附件能力的宿主**：明确给出 `/tmp/<slug>-ux/report.html`（及 `--assets relative` 时同目录 `visual/`）绝对路径与一键打开命令（如 macOS `open /tmp/<slug>-ux/report.html`），并把 Markdown 摘要按对应托管平台授权流程写入 Issue / PR / MR 评论。
