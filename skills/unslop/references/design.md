# Design Unslop（架构反过度设计与前端去 AI 模板味）

用于评审或收敛设计方案、契约草稿与前端界面，识别“看似精致、实则多余”的架构与视觉 slop。

## 架构与契约去 Slop

对照 [`engineering-principles`](../../engineering-principles/SKILL.md)（重点 `laziness-protocol`、`subtract-before-you-add`、`minimize-reader-load`、`migrate-callers-then-delete-legacy-apis`），逐项排查：

- **单实现抽象与中转壳**：只有一个实现却硬抽接口/工厂/Strategy，或只做一层参数透传的 Service/Manager/Adapter 包装。
- **平行状态与补丁字段**：用多个布尔标记或缓存派生字段拼凑状态机，而不是收拢为单一权威状态枚举。
- **虚假兼容与僵尸路径**：没有明确 owner、清退边界或上游契约要求的 `legacy` / `compat` / `v1` 兜底分支与双轨适配。
- **假想未来需求**：当前 L2/L3 没有消费方、仅凭“以后可能扩展”提前引入的配置项、插件点或通用框架。

## 前端 UI 去 AI 模板味

若仓库维护前端设计契约，结合 [`to-design`](../../to-design/SKILL.md) 与项目 `DESIGN.md`（若有）排查：

- **模板堆砌**：无信息层级的 Bento 卡片墙、满屏大圆角加厚阴影、毫无功能意义的渐变背景与发光装饰。
- **失控视觉噪声**：滥用徽章/标签/装饰图标、同一屏出现过多互相抢焦点的强调色或重复占位文案。
- **脱离设计系统**：绕过语义 token 硬编码色值、字号与非网格间距，或为局部修补叠加 `!important` / 一次性样式覆盖。

## 边界

- 只输出具体的**删减、合并或对齐方向**及理由（每条指出可删对象与删除后仍保持的不变量）。
- 涉及 L3 边界、L4 契约或 `DESIGN.md` 的权威修改，回到对应 [`to-architecture`](../../to-architecture/SKILL.md)、[`to-contract`](../../to-contract/SKILL.md) 或 [`to-design`](../../to-design/SKILL.md) 完成闭环，不在本参考中直接改写冻结设计。
