# SSOT Impact Audit

任意 L1-L4 SSOT 变更均从修改前后图推导核查范围；层级只限定事实 owner 与写权限，
不限制读取相关层。材料是当次只读派生输出，不创建仓库内记录、digest 或版本化治理对象。

## Diff routing

| 路径 | Owner |
|---|---|
| `docs/MISSION.md` | L1 Mission |
| `docs/outcome/**`、`docs/user-journey/**` | L2 Outcome / User Journey（含 `UJ-NN.DXX`） |
| `docs/user-story/**` | L2 User Story（SPIDR `Path`/`Rule` + `AC/EX`） |
| `docs/design/**`（含 `UX-NN` 原型与 `DESIGN.md`）、绑定 CSS `:root` | L2 UX 定稿原型（静态 HTML 与视觉设计图资产）及由 UX 语境驱动的前端 UI 设计系统契约（owner `to-design`） |
| `docs/domain/**`、`docs/architecture/**` | L3 Domain / `system-overview.md`（含跨模块 `E2E-NN`）/ 深模块 Module（`## 不变量` 原子编号 `INV-NN`、`## Seams` 接缝级单源定义与消费方指针、L3 组件选型与技术命名空间、访问边界与外部提供方登记） |
| `docs/contracts/**`、原生 schema/DDL、源码、测试（`@covers`）、gate | L4 薄黑盒 Contract（UML + 按需状态机/时序图 + `FT/PBT`）与实现 |
| `docs/ops/**`、`wiki/**` | Ops |

## 统一入口

修改前可按锚点或文件路径反查上下游；修改后以固定 Git 基线核对受影响 SSOT 文件与稳定 ID：

```sh
git diff --name-status <base> -- docs/
git grep -n "<stable-id>" -- docs/
```

命令在消费仓库根目录执行。

先按 `git diff` 列出本次变动的稳定 ID（`OC-*`、`UJ-*`、`US-NNNN/AC-XX`、`UX-*`、`<module>#<seam>`、`<contract>/(FT|PBT)-NN`），再沿稳定 ID 链向上读定义、向下反查全部引用方。源码、`@covers(...)` 测试或 `docs/contracts/**` 变更对契约的受影响选择，在接入 Tier 3 `ssot-lint` 的仓库可运行 `ssot-lint contract --against <base>` 辅助定位；L3 变更不触发数据库扫描或 smoke。
核查范围推导只说明引用关系完整，`semantic_status` 仍须经人工/独立语义审阅确认。
未识别的 SSOT 变更或断链引用必须显式处理，不能解释为没有影响。`README.md` 等派生导航索引仍走[变更验证](../../implement/references/validation.md#gate-命令清单)的文档治理门禁（未接入时报 `NOT_RUN`），不产生业务节点。

## 原文核查循环

1. 读取每个纳入项的旧/新定义及所涉 Journey/Story/Domain/Module/Contract 路径原文，区分变更项、受影响消费者与只读上下文；
   原文若被截断，按文件与行范围重新读取，不能以截断摘要裁决。
   纳入理由不等于语义判断，导航/包含/归属上下文不能自动把共享节点的所有兄弟都变成受影响项。
2. 对相关路径核对合法入口、必需输入与真实生产者、owner 交接、成功/失败/未知/迟到结果和终态承诺。
   至少检验一条合法路径与能区分本次变化的错误候选；`E2E/FT/PBT` 对 `AC` 有引用不等于断言已经覆盖完整路径。
3. 发现未登记的语义依赖时搜索并读取权威原文，用 `--anchor`/`--path` 扩展；记录关系依据，不能按同名词无限扩大范围。找不到输入来源或无法裁决业务合法性时保留未决，不猜测、不默认成功。
4. 每个纳入项分别归入 `updated`、`verified-no-change` 或 `blocked or open uncertainty`。这些结果
   只写当次对话/Issue，不建立持久清单。修复仍通过对应层 owner，不因核查范围扩大获得跨层写权限。
5. 任一 SSOT 同步修改后重算。存在未读相关项、未解析关系或未决语义冲突时不得宣布全链路完成。
   上游可先完成 owner-local 裁决，但必须把下游待同步与整体链路未完成分开报告。

此循环由各 `to-*` 与修改治理规则的执行者共用，不另造平行验收流程。结构检查、语义判断、可执行证明分别报告，机器不解析评审散文来授予通过。

## Questions

1. 实际 diff 改变的最高 owner 是哪一层？
2. 变更前后的相关上游、约束与业务路径是否已读取并保持一致？
3. 哪些递归下游 SSOT、FT、Gate 依赖变化或删除的稳定锚点？
4. 范围内每个 surface 是否已更新、核查后不变，或仍有缺口与未决依赖？
5. 当前规范与仍有效的外部约束是否已写入真正 owner，变更原因是否保留在对应 commit 或 MR？
6. 跨层边两端引入的每个业务名词、前提条件或裁决输入，在产品内或相邻上游载体中是否有明确产生者（拒绝无主伞状词）？
7. 跨越产品边界交由外部人工处理的步骤，是否在边界 owner 处显式写清具体外部业务角色、外部动作、产品不感知/不跟踪外部进度声明及用户回到产品的重入动作？
8. 跨层边两端是否有具体的规则、状态、字段或断言实质对应（无空壳挂名、无未填模板套话、L2 无内部并发机制词、L4 无切片过程尾注）？
9. 下游条款是否严格保持上游已锁定的成功/失败/不证明边界（例如工作就绪、工作范围与重新检查只证明准备事实与本地分流策略生效，不要求观察单次业务资源访问成功）？
10. 涉及 `docs/design/**`、`docs/user-journey/**` 或 `docs/user-story/**` 变更时，是否已通过 `UI/UX ↔ US/UJ` 双向交叉验证（范围内用户可见 `UJ`/`US` 零静默遗漏、非界面项显式标 `non-ui`、原型零无主幽灵功能且口径一致，并与 `DESIGN.md` 闭合）？

## Output

```text
SSOT impact audit:
- highest affected owner:
- changed anchors:
- related upstream and path checked:
- downstream checks required:
- updated:
- verified-no-change:
- blocked or open uncertainty:
```

只列实际检查过的内容。命令与结果直接引用当前 Git、CI、测试或 Ops 输出，不把它们复制成
长期 Evidence 对象。
