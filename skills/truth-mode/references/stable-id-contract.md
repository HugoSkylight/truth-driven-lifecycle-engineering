# SSOT 稳定 ID 契约

创建、修改、拆分、合并或删除任何可被其他载体引用的 SSOT 对象时加载本参考。ID 标识
稳定语义身份,不是展示顺序、表格行号或当前文件位置。

## 单向稳定 ID 链（下游指向上游）

```text
MIS-* ← OC-NNNN ← UJ-NN (步骤 UJ-NN.SXX, 决策点 UJ-NN.DXX) ← US-NNNN/AC-XX (实例 US-NNNN/EX-XX) ← L3 <module>#<seam> / E2E-NN ← L4 <contract>/(FT|PBT)-NN ← path :: Symbol
                                                    ↖ UX-NN (docs/design/, 对齐 DESIGN.md)
```

| Surface | 稳定 ID |
|---|---|
| Mission | `MIS-*`、`GR-M/N*` |
| Outcome | `OC-NNNN` |
| User Journey | `UJ-NN`、步骤 `UJ-NN.SXX`、决策点 `UJ-NN.DXX`（严禁反向引用 `US-NNNN`） |
| User Story | `US-NNNN`、`US-NNNN/AC-XX`、`US-NNNN/EX-XX`（严禁平级互指其他 `US-NNNN`） |
| UX Prototype（L2） | `UX-NN`（`docs/design/UX-NN-<slug>.md` 与同目录定稿 HTML/视觉资产；锚定 `UJ-NN`/节点与 `US-NNNN/AC-XX〔规则名〕` 并对齐 `DESIGN.md`，严禁被 `UJ`/`US` 反向引用或承载业务规则正文） |
| Domain | 稳定 Context 名与 slug、`## 不变量` 原子编号 `INV-NN`（同文件两位编号唯一） |
| Module / Architecture（L3） | `<module>#<seam>`（`docs/architecture/ownership.md` 登记的深模块 slug 与 `## Seams` 表内唯一 kebab-case seam 名）、`E2E-NN`（跨载体流程，唯一归属 `docs/architecture/system-overview.md`） |
| L4 Contract | `<contract-slug>/(FT\|PBT)-NN` |

跨层引用使用上表的稳定 ID。消费仓在自身的文档治理检查中维护项目旧 ID 的迁移规则。

## 生命周期

1. 插入新元素时分配未使用 ID,不得为保持连续而重编号已有元素。
2. 文字澄清且稳定语义身份不变时保留 ID。
3. 角色、目的、业务含义、适用边界或可断言结果发生本质变化时创建新 ID,不得让旧 ID
   指向新的语义身份。
4. 拆分或合并产生新 ID;在同一变更中迁移全部规范引用和派生索引。
5. 删除前先反查并迁移全部消费者。当前 SSOT 删除失效正文,Git 保存历史;已使用 ID
   不得重新分配给另一语义。
6. 跨文件引用使用载体规定的限定格式。Journey 节点使用完整 `UJ-NN.SXX` / `UJ-NN.DXX`；Story 验收与实例使用 `US-NNNN/AC-XX`、`US-NNNN/EX-XX`；L3 模块接缝使用 `<module>#<seam>`（或模块页路径锚点 `docs/architecture/modules/<module>.md#<seam>`），跨载体流程使用非限定 `E2E-NN`；L4 契约检查项使用 `<contract-slug>/(FT|PBT)-NN`；同文件内可使用局部 ID。Glossary 不建立逐词数字命名空间，每个独立术语使用稳定、可读的显式 slug 锚点，例如消费仓库中指向 `docs/GLOSSARY.md#network-change-signal`、链接文字为「网络变化信号」的相对链接。
   跨文件引用 Story 验收与实例时在 ID 后紧跟规则名 `〔…〕`：`US-NNNN/AC-XX〔规则名〕`；`US-NNNN/EX-XX〔规则名〕` 取其所属 AC 的规则名。标题内不写任何 `AC-XX`/`EX-XX`，因此 Story 规则名本身也不得含 `〔`、`〕`、`|` 或 `AC-XX`/`EX-XX`；表格首列仅含单个 ID 的锚点单元格与 Story 文件自身保持裸 ID。默认分支上 `docs/`（不含 `docs/user-story/`）中有效跨文件引用的标题可由可选 Tier 3 `ssot-lint ac-titles`（或消费仓库接入的 `ac-title-check` 目标）从 Story 的 AC/EX 表派生校验，`--fix` 原地回写，未知或已删除 ID 不在该门禁校验范围内，未过 CI 的本地草稿也不自动保证一致。仅快速识别或定位锚点对应的规则名时可直接采信 `〔〕` 内标题而不回查 Story；标题不含前置条件、触发、系统响应或具体 `EX` 场景，凡修改 Story、L3/L4 设计推导、跨层影响核查（含判 `verified-no-change`）、独立评审，以及需要具体业务边界或实例条件的实现与测试任务，仍须读取 `docs/user-story/` 原文。改规则名属于规则 2 的文字澄清，ID 不变；改动 Story 的 MR 由该检查全量扫描下游标题，标题随 `--fix` 跟随。
7. current/base gate 检查 ID 唯一性、类型不变、引用完整以及删除与新增关系;跨历史复用
   由 Git 历史派生检查,不另建可写 ID 台账。人工评审负责判断“同 ID 是否已被改成
   另一语义”。

Delivery Plan 的 `U-*` 只在单个 parent Issue 内标识执行单元,不是 SSOT ID。
它可以引用 Contract ID,但不得进入 L1-L3、Contract 正文或跨 Plan 充当需求身份。

稳定 ID 规则不要求在 SSOT 保存 tombstone、迁移记录或修订日志。影响分析、迁移过程和
评审结论留在 Issue/MR;当前文件只保留仍有效的事实。
