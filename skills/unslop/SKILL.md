---
name: unslop
description: >
  统一反 Slop 入口，按当前对象单跳加载对应参考：起草或润色 L1-L4 文档、需求、MR 与面向人回复（writing）；
  提交前行为保持的 diff 局部简化或存量切片只读反补丁债体检（code）；架构/契约反过度抽象与前端 UI 去 AI 模板味（design）。
  只做表达、结构与冗余清理，不越权修改未裁决语义、安全检查或冻结契约。
---

# Unslop

反 Slop 单跳路由器。只按当前任务对象读取**对应的 1 份参考文件**，不一次全读，不扩写范围。

| 对象 | 典型触发场景 | 读取参考 |
| :--- | :--- | :--- |
| **Writing** | 起草或改写 L1–L4 文档、需求故事、MR/Issue 说明、评审结论或面向人的回复；去 AI 腔与空洞套话 | [writing.md](references/writing.md) |
| **Code** | ① 行为收绿后、评审前的增量 diff 局部简化（`/deslop`）；② 存量模块/切片的只读全局反补丁债体检与挑单落地 | [code.md](references/code.md) |
| **Design** | 架构/契约反过度抽象、去单实现包装与虚假兼容层；前端 UI 去 AI 模板味、对齐设计系统 | [design.md](references/design.md) |

## 总边界

- **只去噪音与补丁债，不越权改事实**：Writing 不补齐未裁决的业务语义；Code 局部简化不削弱安全检查与契约断言，存量体检默认只读；Design 权威修订回到对应 `to-architecture` / `to-contract` / `to-design`。
- **不以净减行数为指标**：目标是更清晰的心智模型、更少偶然复杂度与更低读者负担；无可清理项时直说「无需改动」，不制造 cosmetic churn。
