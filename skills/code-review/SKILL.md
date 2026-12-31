---
name: code-review
description: 对固定 base 到当前变更的 diff 做独立高阶评审（含高风险对抗破坏探针与有界增量复审），对照 L4 Contract、L2 `US/AC/EX` 与近端 `AGENTS.md`，按 `blocker/should/nit` 分级并用 5 级安全置信梯核实高风险事实。用户要求 review、评审 diff/PR/MR 或 implement 收口进入交付前触发；只报告不修复，分歧未决时升级 council。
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

**模型准入、独立性与外送预授权规则**：
- 评审只允许派发**异于作者模型提供方/族**的独立高阶推理评审模型（按 [能力适配](../truth-mode/references/capabilities.md) 的 `review` 绑定与 [多 Harness 派发](../truth-mode/references/dispatch.md) 执行；具体模型绑定只放在个人配置 `ssot-models.md` 中，路径见 `<ssotctl> setup check` 的 `paths.models`，不进仓库 SSOT，不以低阶模型凑数）。
- **`NON_INDEPENDENT_REVIEW` 硬边界**：`inline fallback`、作者同模型自审或同厂商同模型族互审（含同代变体及高/同/低推理档位）**一律不得冒充独立评审**，必须显式输出 `NON_INDEPENDENT_REVIEW` 标记，且**不能满足**核心或非平凡 MR 的独立评审前置条件。
- **源码外送一次性预授权与异族回退链**：允许用户在个人配置（如 `<ssotctl> peer trust grant <id> --mode read-only --scope global|repo` 或宿主个人配置，绝不写入仓库 SSOT）中一次性声明已授权的跨模型评审端点与仓库范围，以及显式的异族备选评审模型链（每个备选同样必须满足跨模型族，否则如实报不可用）。已配置授权的跨模型评审不再每次中途卡交互门；未配置授权时显式返回 `REVIEW_EGRESS_UNAUTHORIZED` 并 fail-closed，**绝不静默降级为自审，也不得在故障/限流时静默换用未授权或同族模型**。
- 将固定 base、`base...HEAD` 完整三点 diff、命中的 Spec 来源与近端 `AGENTS.md` 传递给独立评审上下文。

## 3. 评审重点、首轮分级、有界增量复审与按需 [`council`](../truth-mode/workflows/council.md) 会审

1. **单轨聚焦五类机器查不到的真实问题**（注释、层序与生产代码的复杂度、重复率已由 implement 确定性门禁拦截，不重复审查）：
   - 契约与业务语义缺口：Spec（`US/AC/EX`、设计图与 `E2E/FT/PBT` 账本）要求但缺失、半完成或语义不符的行为；
   - 真实运行缺陷：安全边界、并发竞态、崩溃恢复、迟到/乱序代际处理或资源泄漏 bug；
   - 测试反假绿：检查 `E2E-* / FT-* / PBT-*` 断言是否真正拒绝 `FT` 声明的 `Reject` 错误候选、验证 `PBT` 的 `ForAll / Hold` 不变量（拒绝空壳、mock 回显或字段搬运）；
   - 精简度：本 diff 新增的代码或测试可删除而不降低契约 `Reject` 覆盖、增量覆盖率与变异杀死率时，按 `should` 报告删除方向（完整判据与证据要求见 [review rubric](references/review-rubric.md#评分表)）。被引用不等于非冗余，仅为满足工具指标新增的单调用方包装、返回值或分支，以及复制整套夹具仅换输入的测试，同样按 `should` 报告。评审只报告不改文件，并复核执行者的简化结论，检查测试冗余是否已清理。
   - 契约防线防弱化（仅当 `base...HEAD` 修改 `docs/contracts/` 时必检）：逐行比对 `<base>` 与 `HEAD` 的 Contract 语义；凡未经授权删除或语义弱化基线 `### 不变量与禁止漂移` 条目、`<<seam>>` 签名、`FT-*` `Reject:` 错误候选或 `PBT-*` `ForAll / Hold` 不变量的改动，一律定级为 `blocker`（见 [单 Unit 直通快车道](../ship-workflow/references/milestone-integration.md#autopilot-full-direct-to-default-branch)）。
   - **改测试反问生产前提（红线）**：凡 `base...HEAD` 修改既有测试的时钟、顺序、重试、超时、跳过逻辑或删除断言，作者与评审必须显式证明生产路径在同等时钟偏差、并发竞态或乱序下不失效；缺少生产侧证明一律判 `blocker`。
   - **高风险对抗破坏探针（Adversarial Probe Gate）**：当 diff 触及并发、锁、缓存、重试、连接池、调度、超时、批量写入或数据迁移时，**默认要求异族独立评审实跑对抗破坏探针**，不得仅靠静态读 diff 与作者单测放行；至少针对以下 5 类坏边界实测验证 1–2 项：
     1. 生产默认参数贴顶（例如执行耗时等于调度周期或超时上限，如 `60s == timeout 60s`）；
     2. 快失败风暴与跨层嵌套重试放大；
     3. 底层库默认空闲/回收超时（例如连接池默认 `keepalive_expiry=5s`）；
     4. 最大声明批次或真实随机分布规模下的数据库 `EXPLAIN (ANALYZE, BUFFERS)`；
     5. 不 mock 紧邻层（连接池、重试、跨事件循环或权威状态源）的真实串联行为。
   - **退役 / 性能 / 告警根治双证**：宣称接口无调用方、旧路径退役清零、或 P99/告警已根治时，必须同时给出：① 全仓静态引用扫描 + **同机制模式横扫**（不只查单个改动符号，须扫同仓同类配置、协议或并发模式）+ **检索工单系统 open issues 中同类未决项**；② 运行态遥测（Metrics / Traces / Logs）实证。无集群或遥测访问权限时显式标注 `LIVE_UNVERIFIED`，阻断盲目下线或宣称全局根治。
   - **高风险影响面与 5 级安全置信梯**（触及安全边界、并发、状态机、跨模块/协议边界或高危重构时必用）：不罗列几十条“可能出事”的空泛猜测，先挑出**本次改动之所以安全依赖的 1–2 个核心事实**，再标明每个事实的实证停在哪一级：`L1 口头声称（单独无效）→ L2 指到具体源码 file:line → L3 逐跳推演证明坏路径不可达 → L4 写脚本或单测调真实代码跑通 → L5 真实运行态复现与读回`。**核心安全事实仅停在 `L1–L2` 时，结论必须判为 `unproven` 并阻断合入就绪（merge-ready）判定**，同时给出最小实跑验证命令——仅靠“如实披露 `NOT_RUN`”不得放行。
2. **三级分级、防扩面与有界增量复审（`blocker | should | nit`）**：
   - **诚实否决权**：`No` 是合法裁决——对不值得合入、过度工程或偏离目标的改动直接给出 `blocker`/否决与代码证据，不为了礼貌或避免返工而放行。
   - 按 `blocker | should | nit` 分级裁决：
     - `blocker`：目标场景功能错误、安全/并发/数据丢失缺陷、破坏契约 `E2E/FT/PBT` 或门禁、改测试未证生产前提、高风险安全事实停在 `L1–L2`（`unproven`）、退役/根治缺双证；
     - `should`：真实调用方会触发的 bug、违反契约不变量、模块层序硬规则，或本 diff 新增的可删除冗余（见精简度）；
     - `nit`：评审建议新增的罕见理论旁路、额外防御性兼容、风格偏好或顺手扩写面（scope creep）。
   - **生产可达性门槛（反合成复现陷阱）**：`L4` 脚本/单测跑出失败**不自动构成 `blocker` 或 `should`**——定 `blocker`/`should` 必须先满足[场景推导与爆炸半径边界](../truth-mode/references/design-method.md#场景推导与爆炸半径边界)，指明**真实生产入口可达路径**与实际爆炸半径。凡需绕过上游契约不变量喂“正式上游不会产出的矛盾输入”、用测试桩/数据库触发器在单进程相邻系统调用微秒窗口内强插多步外部变更、或无契约依据叠加 `≥3` 重独立故障才能触发的合成反例，**一律定为 `nit` 并 `dismissed`**，严禁阻断合入或迫使生产代码堆叠特例分支。
   - **首轮收口与有界增量复审**：常规交付路径默认 1 轮完整独立评审（direct 每 Unit 1 轮，MR 树根 MR 1 轮），只修确认属实的 `blocker` 与 `should`，**对 `nit` 一律写明理由拒绝（`dismissed`）**，严禁为讨好评审顺手扩写面。**但当首轮存在已确认 `blocker`，或修复触及安全、并发、数据迁移生产路径时，禁止“修完即收口不复审”**——必须由独立评审上下文对 **修复增量 diff + 受影响不变量** 执行 1 次有界增量复审：复审范围严格锁定于上轮未决项与本次修复增量新引入的真实回归（修复引入的新缺陷可判 `blocker`），严禁借复审对首轮已放行代码追发明新 `nit`、合成反例或扩写新需求。MR 树的修复以新提交落在集成分支。结果只写进 Issue/MR 评论，不在仓库或 MR 正文建立固化的 Review 记录。
3. **按需 [`council`](../truth-mode/workflows/council.md) 多模型独立会审**：仅当主控与 Reviewer 对 `blocker` 无法凭代码/测试证据达成一致，或用户显式要求时，才升级 [`council`](../truth-mode/workflows/council.md)（多模型独立只读会审），由 `arbitration` 角色绑定的高阶裁决模型对照事实 owner 与证据核实裁决。

## 4. 汇总与边界

评审结论只写进原生 Issue/MR 评论（不在仓库或 MR 正文建立固化的 Review 记录、JSON 或 SHA 数据库），并必须包含以下可核验头信息：
- 固定 `base...HEAD` SHA、作者模型 ID、评审模型 ID、评审模型提供方/族（非独立时显式标 `NON_INDEPENDENT_REVIEW`）、评审证据级别（`L1–L5`，核心安全事实停在 `L1–L2` 标 `unproven` 且阻断合入就绪）、以及未跑检查项。

发现项逐条返回 `file:line or hunk`、`[blocker|should|nit] finding`、`spec_or_rule_quote` 与 `disposition`（`fixed` / `dismissed` / `escalated`）；无发现时返回 `clean` 并写明上述头信息。
- **输出预算**：无 `blocker`/`should` 且无 `unproven` 阻断时直接判 `clean`，禁写逐条规格符合长表或精简度自证段，仅输出「结论 + 可核验头信息 + 未运行检查 + 拒绝扩面的 `nit` 一行摘要」（总长 ≤15 行）；有发现或 `unproven` 时直列发现项、定位、证据级与最小复现命令，不写过场白。
- **仓外临时复现与只读沙箱止损**：允许只读评审在 `/tmp` 临时目录编写并执行一次性复现脚本或对抗探针单测（结束后立即清理，严禁写入代码仓库）；若因只读沙箱或无缓存权限导致测试首次失败，立即标记 `NOT_RUN` 并给出本地复跑命令，不再重试同类命令（涉及核心安全事实且停在 `L1–L2` 时仍按 `unproven` 阻断合入就绪）。
- 传入 PR 号、URL 或分支名只选择评审范围，不授予切换工作树或修改代码的权限。
- 跨模型源码外送遵循第 2 节个人配置一次性预授权模型；未预授权时必须先按 [`interaction-gates`](../ship-workflow/references/interaction-gates.md) 取得针对具体接收方与范围的授权，缺失时输出 `REVIEW_EGRESS_UNAUTHORIZED` 并 fail-closed，绝不静默降级或换模型。
- 发现 Contract/Frozen Test/Gate 等冻结设计问题只提出结论，修复按单级向上移交原则交给对应
  owner；本 Skill 不修改冻结语义。
