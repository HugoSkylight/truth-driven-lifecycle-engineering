# 全场景渐进真源接入（新/旧项目 × 简单/复杂项目）

TDLE 的目标是不论**新项目还是旧项目、简单项目还是复杂项目**，都能按当前复杂度零负担启用 AI Native Truth-Driven 开发，并在演进中无缝升级，绝不强迫一步到位或停工补齐历史债。

## 1. 四级渐进真源阶梯（由用户决定，不强制）

| 档位 | 适用场景 | 仓库最少真源物 | 启用的技能与门禁 | 升级路径 |
| :--- | :--- | :--- | :--- | :--- |
| **档 A · 零文档通用工程档** | 旧仓首日体验、一次性脚本、无 `docs/` 小修复 | 零新增文档 | `clarity` · `engineering-playbooks`（如 `bug-fix`/`perf-issue`）· `engineering-principles` · `unslop` · `code-review` · `ship-workflow` · `retro` | 触及核心不变量或反复回归模块时，单切片升档 B |
| **档 B · 契约先行 / 绞杀者切片档（Contract-First）** | **简单新项目**（CLI/小服务/MVP）或**旧项目渐进收编高危模块** | 仅 1 份 `docs/contracts/<slug>-contract.md` + 测试中的 `@covers(...)` | `to-contract`（无需先建 L1/L2/L3）→ `implement` → `<ssotctl> verify contract` + `<ssotctl> readiness --verify-implementation` | 业务规则增多时补 `docs/user-story/` 升档 C，原有 `FT/PBT` 与 `@covers` 全量复用 |
| **档 C · 业务故事 + 轻量契约档（L2 + L4 合层）** | 业务规则清晰、但架构边界一眼明白的单体或中型项目 | `docs/user-story/`（+ 可选 `MISSION`/`outcome`/`user-journey`）+ `docs/contracts/` | `clarity` → `to-story` → 跳过 L3 直入 `to-contract` → 单 Unit 免 Plan 直入 `implement` | 模块裂变或出现 ≥2 个运行载体时，拆出 `docs/architecture/` 升档 D |
| **档 D · 全量四层企业 SSOT 档（L1–L4 + DAG）** | 多运行载体、强并发/状态机、多人长期演进产品 | 完整 L1–L4 + `docs/.ssot.json` | 全套 `to-outcome` → `to-story` → `to-architecture`（按需 DDD）→ `to-contract`（按需 Quint/Lean）→ `to-plan` → `implement` → `ux-acceptance` → `retro` | 持续通过 `retro` Dreaming 减熵 |

`<ssotctl> verify contract` 按磁盘事实自动适配档位，无需手工切开关：
- 无 `docs/user-story/` 且无 `docs/architecture/` → 自动按 **Contract-First（档 B）** 校验（仍严格拦截空账本、缺 `不变量与禁止漂移`、缺 `Reject:`、`<<seam>>` 漏覆盖、硬编码行号与虚假 `US-NNNN/AC-XX` 引用）；
- 有 `docs/user-story/`、无 `docs/architecture/` → 自动按 **L2+L4 轻量合层（档 C）** 校验；
- 两者皆有 → 自动按 **全量 L1–L4（档 D）** 强闭合校验。

## 2. 旧项目（Brownfield）三步绞杀者收编法（Strangler Truth）

严禁要求存量老仓先停产补齐全仓 L1–L4 文档；按**改动切片**逐块收编：

1. **先止血体检，不动老架构**：对要改动的存量切片先跑 [`unslop (code)`](../../unslop/references/code.md#档-2存量切片只读反补丁债体检survey--挑单落地) 只读 Survey 或 [`bug-fix`](../../engineering-playbooks/playbooks/bug-fix.md) 摸清真实边界与历史护栏。
2. **只为本次改动切片立第 1 份契约（档 B）**：在 `docs/contracts/<slug>-contract.md` 写清该切片的不变量、`<<seam>>` 与 `FT/PBT`（含 `Reject:`），测试用 `@covers(<slug>/FT-NN)` 认领；旧代码原样保留。CI 只对改动面跑 `<ssotctl> verify contract --against <base>` 与 `<ssotctl> readiness --verify-implementation`。
3. **随业务长大渐进补齐归属（升档 C/D）**：需要多模块隔离时再建 `docs/architecture/ownership.md`，并在 `docs/.ssot.json` 中用 `unowned_pending`（暂未拆分的旧目录）、`unowned_exempt_roots`（非产品工具）与 `legacy_unclaimed_allowlist`（历史未认领行）隔离存量包袱（配置字段见 [project.md](project.md)），确保每笔新变更 100% 干净。

## 3. 新项目（Greenfield）起步建议

- 需求尚模糊 → 先让 [`clarity`](../../clarity/SKILL.md) 厘清术语、前提与外部验收，再由用户选档 B / C / D。
- 确定只做简单工具或单服务 MVP → 直接选档 B（`to-contract` → `implement`），10 分钟就能跑通契约 + `@covers` 反假绿。
- 明确要长期演进的多服务产品 → 选档 C 或档 D，按 [project.md](project.md) 初始化 `docs/MISSION.md` 与 `docs/README.md`。
