# Interaction, Geometry & Motion Invariants

仅在涉及图标规格、渐进披露控件、桌面多级菜单控制器或动效与微交互精修时读取本文件。

## 图标

同一前端 surface 内统一图标尺寸与描边规格（默认推荐 `18px` 图标、`1.5px` 描边，置于 `24x24` 透明外框内，或以该 surface `DESIGN.md` 的 `Layout` 章节为准）。

## 渐进披露

hover 才显露的控件必须同时响应 `:focus-within`，键盘与指针看到同一组操作。

## 桌面多级菜单控制器

多级菜单由单一状态机驱动，不使用嵌套的布尔 hover 定时器：

```mermaid
stateDiagram-v2
    [*] --> closed
    closed --> opening: pointer enters trigger
    opening --> open: dwell elapsed
    opening --> closed: pointer leaves trigger
    open --> aiming: pointer moves toward submenu
    open --> closing: pointer leaves menu
    aiming --> open: pointer reaches submenu
    aiming --> closing: cursor leaves safe triangle
    closing --> open: pointer re-enters menu
    closing --> closed: grace elapsed
    open --> closed: escape pressed
```

`aiming` 状态下的光标朝向判定是一个纯几何谓词，输入完全由参数给出，不读取 DOM 与时间：

```ts
type Point = { x: number; y: number };

// 以 prevCursor 为顶点、submenu 近侧边的上下端点为底边构成安全三角形。
export function pointInTriangle(
  cursor: Point,
  prevCursor: Point,
  submenuTop: Point,
  submenuBottom: Point,
): boolean {
  const side = (a: Point, b: Point, p: Point) => (b.x - a.x) * (p.y - a.y) - (b.y - a.y) * (p.x - a.x);
  const d1 = side(prevCursor, submenuTop, cursor);
  const d2 = side(submenuTop, submenuBottom, cursor);
  const d3 = side(submenuBottom, prevCursor, cursor);
  const hasNegative = d1 < 0 || d2 < 0 || d3 < 0;
  const hasPositive = d1 > 0 || d2 > 0 || d3 > 0;
  return !(hasNegative && hasPositive);
}
```

控制器每次 `pointermove` 只计算一次该谓词：在三角形内保持 `aiming`，离开则进入 `closing`；`Escape`、方向键与 `Enter` 走独立的键盘路径，不依赖指针状态。

## 动效验收标准

承接 [`ux-acceptance`](../../ux-acceptance/SKILL.md) 动效与微交互回流或精修前端交互时，按状态变化逐项核查（出现、消失、移动、变大小、换内容、换图标、数值跳动、按下、悬停、加载、完成、出错），并满足以下 7 条验收标准：

1. **解释因果而非装饰**：动效用来交代状态从哪来、到哪去、与什么相关，不添加无因果意义的装饰动画。
2. **全站统一曲线与节奏**：同一类状态变化复用统一缓动曲线与时长节奏，收敛到该 surface 既有约定或 CSS 变量，不在组件内各自发明。
3. **克制且高频操作更快**：快、轻、不抢戏；用户反复触发的高频操作过渡更短，宁可少动也不乱动。
4. **跟手且可打断**：拖动、缩放等连续手势直接跟手；动画进行中再次操作可立即响应并自然接续，不阻塞输入。
5. **不付性能代价**：仅对必要属性做动画（优先合成层属性如 `transform`、`opacity`），长内容区保持流畅，避免触发昂贵重排。
6. **不引入新问题且尊重减少动态偏好**：不抖动、不闪烁、不重排、不溢出遮挡，并尊重系统 `prefers-reduced-motion`（启用时降级为瞬时切换或极简淡入）。
7. **跨视口与主题均成立**：在手机、窄窗、宽屏以及深色/浅色主题下均成立。
