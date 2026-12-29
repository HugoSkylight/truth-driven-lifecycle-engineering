---
name: code-review
description: 对固定 base 到当前变更的 diff 做单轮独立高阶评审，对照 L4 Contract、L2 `US/AC/EX` 与近端 `AGENTS.md`，按 `blocker/should/nit` 分级并用 5 级安全置信梯核实高风险事实。用户要求 review、评审 diff/PR/MR 或 implement 收口时触发；只报告不修复，分歧未决时升级 council。
---

# Code Review

对 `HEAD` 与调用方给定固定点之间的 diff 做单轨独立高阶评审。确定性门禁（按[变更验证](../implement/references/validation.md#gate-命令清单)的零散文注释、模块层序与变更质量门禁，未接入时报 `NOT_RUN`）已覆盖的规范与阈值，不再拆分 Standards 与 Spec 双轴重复复读 Linter 结果。本 Skill 只产出评审结论：不修改文件、不提交、不建分支、不开 MR。

固定范围有效后，按 [工程原则](../engineering-principles/SKILL.md) 加载命中原则辅助判断，不替代契约事实，也不授予修改权限。

本 skill 只接收完整交付 diff。内部 Unit 的提交自检只要求 [`implement`](../implement/SKILL.md#unit-生命周期与收口位置) 分配给该 MR 的取证，不把评审维度表当成逐 Unit 的独立评审或正式变异要求。根评审时，所有认领检查和适用风险证据都必须实跑。

## 1. 固定点

固定点是调用方给出的 commit、branch、tag 或 merge-base；未给出时先问，不猜。[`implement`](../implement/SKILL.md) 的 direct 路径给出 Unit 起点；Unit MR 树给出根 base（`git merge-base origin/<default> <集成分支 head>`），`HEAD` 为集成分支 head，不评审中间 Unit MR，也不拆成逐 Unit 子评审。一次性确定范围：

```sh
git rev-parse --verify <fixed-point>^{commit}
git diff <fixed-point>...HEAD      # 三点：与 merge-base 比较
git log <fixed-point>..HEAD --oneline
```

引用不可解析或 diff 为空时在此停止，不带着无效范围派发评审。

## 2. 来源与派发

- Spec 来源按序查找本变更所属 Issue/MR/Plan Unit（MR 树按 Plan `Delivery carrier` 的 Scope 指针与 `Delivery DAG` 认领的全部检查）、调用方显式给出的路径、已接受的 L4 Contract（`UML classDiagram <<seam>>`、`stateDiagram-v2`、`sequenceDiagram` 与 `E2E-*`/`FT-*`/`PBT-*` 账本）及对应 L2 `US-NNNN/AC-XX`（与 `EX-XX`），命中即止；所选来源内出现的 Contract/账本/AC/EX 指针随来源一并读取。三者都不存在时返回 `no spec available`，不得由实现反推需求。
- 仓库约束与评审维度：读取目标文件最近的 `AGENTS.md`；仅当 diff 涉及清退/删除能力或前端样式面、或需核对完整 6 维评分表时再按需读取 [review rubric](references/review-rubric.md)；机械门禁已覆盖的格式、注释与规模阈值不重复报告。

**模型准入规则**：评审只允许派发独立的高阶推理评审模型（按 [能力适配](../truth-mode/references/capabilities.md) 的 `review` 绑定执行；具体模型绑定只放在当前宿主的个人配置 `ssot-models.md` 中，路径见 `<ssotctl> setup check` 的 `paths.models`，不以低阶模型凑数）。**评审盲隔（禁止透传实现解释）**：向独立评审上下文只传递固定 base、`base...HEAD` 完整三点 diff（含适用未跟踪文件）、命中的 Spec / 验收标准与近端 `AGENTS.md`，**严禁附带作者或主控对实现思路的解释、取舍自辩或“已通过”自述**，避免评审者被实现叙事带偏；宿主不支持独立子代理时在结论中如实披露 `inline fallback`。

## 3. 评审重点、单轮分级收口与按需 [`council`](../truth-mode/workflows/council.md) 会审

1. **单轨聚焦五类机器查不到的真实问题**（注释、层序与生产代码的复杂度、重复率已由 implement 确定性门禁拦截，不重复审查）：
   - 契约与业务语义缺口：Spec（`US/AC/EX`、设计图与 `E2E/FT/PBT` 账本）要求但缺失、半完成或语义不符的行为；
   - 真实运行缺陷：安全边界、并发竞态、崩溃恢复、迟到/乱序代际处理或资源泄漏 bug；
   - 测试反假绿：检查 `E2E-* / FT-* / PBT-*` 断言是否真正拒绝 `FT` 声明的 `Reject` 错误候选、验证 `PBT` 的 `ForAll / Hold` 不变量（拒绝空壳、mock 回显或字段搬运）；
   - 精简度：本 diff 新增的代码或测试可删除而不降低契约 `Reject` 覆盖、增量覆盖率与变异杀死率时，按 `should` 报告删除方向（完整判据与证据要求见 [review rubric](references/review-rubric.md#评分表)）。被引用不等于非冗余，仅为满足工具指标新增的单调用方包装、返回值或分支，以及复制整套夹具仅换输入的测试，同样按 `should` 报告。评审只报告不改文件，并复核执行者的简化结论，检查测试冗余是否已清理。
   - 契约防线防弱化（仅当 `base...HEAD` 修改 `docs/contracts/` 时必检）：逐行比对 `<base>` 与 `HEAD` 的 Contract 语义；凡未经授权删除或语义弱化基线 `### 不变量与禁止漂移` 条目、`<<seam>>` 签名、`FT-*` `Reject:` 错误候选或 `PBT-*` `ForAll / Hold` 不变量的改动，一律定级为 `blocker`（见 [单 Unit 直通快车道](../ship-workflow/references/milestone-integration.md#autopilot-full-direct-to-default-branch)）。若 `base...HEAD` 同时修改项目指令、Harness 配置或 CI/门禁/lint 定义（如 `.claude/**`、`CLAUDE.md`、`AGENTS.md`、`.github/workflows/**`、`.gitlab-ci.yml`、`.ssot-lint.json` 或 linter/质量阈值配置），同样逐行核查：凡未经授权放宽、跳过或绕过检查以换取通过的改动，一律定级为 `blocker`。
   - **高风险影响面与 5 级安全置信梯**（触及安全边界、并发、状态机、跨模块/协议边界或高危重构时必用）：不罗列几十条“可能出事”的空泛猜测，先挑出**本次改动之所以安全依赖的 1–2 个核心事实**，再标明每个事实的实证停在哪一级：`L1 口头声称（单独无效）→ L2 指到具体源码 file:line → L3 逐跳推演证明坏路径不可达 → L4 写脚本或单测调真实代码跑通 → L5 真实运行态复现与读回`。核心安全事实仅停在 `L1–L2` 时不得判安全，须标 `unproven` 并给出最小实跑验证命令。
2. **三级分级与单轮收口纪律（`blocker | should | nit`）**：
   - **诚实否决权**：`No` 是合法裁决——对不值得合入、过度工程或偏离目标的改动直接给出 `blocker`/否决与代码证据，不为了礼貌或避免返工而放行。
   - 按 `blocker | should | nit` 分级裁决：
     - `blocker`：目标场景功能错误、安全/并发/数据丢失缺陷、破坏契约 `E2E/FT/PBT` 或门禁；
     - `should`：真实调用方会触发的 bug、违反契约不变量、模块层序硬规则，或本 diff 新增的可删除冗余（见精简度）；
     - `nit`：评审建议新增的罕见理论旁路、额外防御性兼容、风格偏好或顺手扩写面（scope creep）。
   - **生产可达性门槛（反合成复现陷阱）**：`L4` 脚本/单测跑出失败**不自动构成 `blocker` 或 `should`**——定 `blocker`/`should` 必须先满足[场景推导与爆炸半径边界](../truth-mode/references/design-method.md#场景推导与爆炸半径边界)，指明**真实生产入口可达路径**与实际爆炸半径。凡需绕过上游契约不变量喂“正式上游不会产出的矛盾输入”、用测试桩/数据库触发器在单进程相邻系统调用微秒窗口内强插多步外部变更、或无契约依据叠加 `≥3` 重独立故障才能触发的合成反例，**一律定为 `nit` 并 `dismissed`**，严禁阻断合入或迫使生产代码堆叠特例分支。若外层工作流触发复审，复审范围严格锁定于“上轮未决项 + 本次修复 diff 新引入的真实回归”，禁止对首轮已放行代码逐轮追发明新对抗样例。
   - **单轮收口**：每条交付路径只跑 **1 轮**独立评审（direct 每 Unit 1 轮，MR 树根 MR 1 轮），只修确认属实的 `blocker` 与 `should`，**对 `nit` 一律写明理由拒绝（`dismissed`）**，严禁为讨好评审顺手扩写面；修复后按 [`implement`](../implement/SKILL.md#unit-生命周期与收口位置) 完成适用复验即收口（是否追加 [`unslop`](../unslop/SKILL.md) 由用户或外层编排按需决定），不再为局部修复循环重派多轮评审。MR 树的修复以新提交落在集成分支。结果只写进 Issue/MR 评论，不在仓库或 MR 正文建立固化的 Review 记录。
3. **按需 [`council`](../truth-mode/workflows/council.md) 多模型独立会审**：仅当主控与 Reviewer 对 `blocker` 无法凭代码/测试证据达成一致，或用户显式要求时，才升级 [`council`](../truth-mode/workflows/council.md)（多模型独立只读会审），由 `arbitration` 角色绑定的高阶裁决模型对照事实 owner 与证据核实裁决。

## 4. 汇总与边界

逐项返回 `file:line or hunk`、`[blocker|should|nit] finding`、`spec_or_rule_quote` 与 `disposition`（`fixed` / `dismissed` / `escalated`）；无发现时返回 `clean` 并写明固定 base、diff 范围与评审模型。结果只写进 Issue/MR 评论，不在仓库或 MR 正文建立固化的 Review 记录。
- **输出预算**：无 `blocker`/`should` 时直接判 `clean`，禁写逐条规格符合长表或精简度自证段，仅输出「结论 + 固定范围 + 未运行检查 + 拒绝扩面的 `nit` 一行摘要」（总长 ≤15 行）；有发现时直列发现项、定位、证据级与最小复现命令，不写过场白。
- **只读沙箱止损**：测试命令因只读沙箱或无缓存权限首次失败后立即标记 `NOT_RUN` 并给出本地复跑命令，不再重试同类命令。
- 传入 PR 号、URL 或分支名只选择评审范围，不授予切换工作树或修改代码的权限。
- 不外送源码给外部模型或 peer；需要跨模型评审时先按 `ship-workflow` 的 interaction gates
  取得针对具体接收方与范围的授权。
- 发现 Contract/Frozen Test/Gate 等冻结设计问题只提出结论，修复按单级向上移交原则交给对应
  owner；本 Skill 不修改冻结语义。
