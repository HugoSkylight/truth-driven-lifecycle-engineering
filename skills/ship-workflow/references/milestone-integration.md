# 分支拓扑与 MR 树集成（`Autopilot-full` & `Autopilot-stack`）

## Contents

- Topology Modes
- Autopilot-full (Direct to Default Branch)
  - Single-Unit Direct Fast-Track（单 Unit 直通快车道）
- Autopilot-stack (Rooted MR Tree)
- Stable Ancestry
- Authority Boundary & Design Amendment
- Landing（merge-ready 停步 vs 显式授权合入）

## Topology Modes

交付拓扑只有两种，**不强绑 `milestone/<iid>-*` GitLab `protected_branches`**：

1. **`Autopilot-full`（direct MR）**：完整单 Unit，或彼此独立、各自完整的 Unit，从消费仓默认分支按消费仓分支约定切出工作分支，MR target 为消费仓默认分支。
2. **`Autopilot-stack`（根 MR 树）**：同一 US 或功能需要多个 Unit 时，各 Unit MR 按真实依赖汇聚到集成分支，再由 Parent Plan `Delivery carrier` 记录的唯一根 MR 进入消费仓默认分支。

## Autopilot-full (Direct to Default Branch)

- 适用：单 Unit 免拆任务，或物理写面（`Write surface`）互不重叠、各自完整的同波次 Unit。
- 分支与合入：各 Unit 在隔离 worktree 从最新消费仓默认分支开发，开 MR 前同步最新消费仓默认分支并按 [submit Pre-MR Check 第 9 条](submit.md#pre-mr-check)条件式复验受影响最小门禁。
- 完成判据：MR 合入消费仓默认分支且 merge commit 可从消费仓默认分支的 Git commit ancestry 到达时，该 Unit 才判定为 `done`。

### Single-Unit Direct Fast-Track（单 Unit 直通快车道）

- **准入条件（必须全部满足）**：
  1. 靶向消费仓默认分支的完整单 Unit（`Autopilot-full`），无前置 `Depends on` 依赖且无需共享底座 `U-00`；
  2. **零 L1–L3 改动**：不触及 `docs/MISSION.md`、`docs/outcome/`、`docs/user-journey/`、`docs/user-story/`、`docs/domain/`、`docs/architecture/`；
  3. **零契约防线削弱**：相对 base Contract 不删除 `### 不变量与禁止漂移` 条目、不删除 `<<seam>>` 类或既有 `E2E-* / FT-* / PBT-*` 检查 ID、不移除既有 `FT` 的 `Reject:` 或清空既有 `PBT` 的 `Hold`（确需改动 L1–L3 或删改既有契约防线时，必须先走消费仓默认分支独立 Design Amendment MR）；
  4. 取得当前用户对「混合 `docs/contracts/<module>/<slug>-contract.md` + 代码 `Write surface`」的明确授权（遵循 [interaction gates](interaction-gates.md)）；
  5. SSOT 路径增删仍按 [SSOT MR](submit.md#ssot-mr改动-l1l4-设计文档) 的「一次审得完」规模拆分（仅控制单次审阅规模，不禁止混合代码写面）。
- **单轮双闭环（免拆双 MR，同质防弱化）**：在同一分支内先落契约与 Red-first 测试、再写实现，直接开 1 张 Direct MR：
  1. **机械就绪闭环**：若项目已接入 Tier 3 `ssot-lint`（或等价 `make contract-check`），实施收口对认领契约执行 `ssot-lint readiness --verify-implementation` 与 `make contract-check AGAINST=<base>`（对混合 `docs/contracts/` + 代码交付禁用新增/改写账本行的 `inherited_debt` 设计态豁免、校验新契约或新增 `classDiagram` 生产类型与存储实现来源，并机械拦截删除基线契约、`<<seam>>`、检查 ID、不变量条目或清空 `PBT Hold` 的行为）；未接入时在独立评审与测试实跑中逐项核验；
  2. **独立评审防弱化闭环**：首轮独立 [`code-review`](../../code-review/SKILL.md) 在 diff 含 `docs/contracts/` 时必须逐行比对 `<base>` 与 `HEAD` 的契约语义，确认未弱化既有不变量、`<<seam>>` 签名、`FT Reject` 或 `PBT Hold`；
  3. **SSOT 审阅要素**：MR 正文同时附 [submit](submit.md#ssot-mr改动-l1l4-设计文档) 要求的变更图与合并前核对。

## Autopilot-stack (Rooted MR Tree)

- 树的事实源：Parent Plan 的 `Design baseline` `- Target: <branch>@<sha>` 声明集成分支与基线；`Delivery carrier` 写 `- Scope:`（US/AC 指针或完整功能）与 `- Root MR: none | !IID`；`Delivery DAG` 行的 `Target` 只在 Unit 需要并入父 Unit 分支时覆写为 `<parent-unit-branch>@<sha>`。`Depends on` 是实施依赖，不从 MR target 推断。
- 解析后的 target：Unit 行 `Target` 非空取其分支，留空取集成分支。每个 `Depends on` 的前置 Unit 必须 `done`，且其合入提交可由后继的实际 target 追溯，才派发后继。Unit MR 的实际 target 与声明不一致时停止受影响分支；未获本 Plan 栈式推进授权时不自行 retarget，仅由单一拓扑写者按授权修正。
- 只有根 MR 指向消费仓默认分支：集成分支和任何 Unit `Target` 都不得是消费仓默认分支，Unit MR 不得指向消费仓默认分支。
- 单一拓扑写者（Single Topology Writer）：Unit owner 只推送自身分支并报告 head 与 base SHA。创建集成分支、retarget（`glab mr update <iid> --target-branch <branch>`）、rebase、force-push、创建根 MR 与回写 `Root MR: !IID` 只由一个写者执行；涉及共享分支与 force-push 的动作先取得 [interaction gates](interaction-gates.md) 授权（已获本 Plan 非消费仓默认分支 `Target` 栈式推进明确授权时的树内复用范围见 [interaction gates](interaction-gates.md)），改后 read-back。集成分支由该写者从消费仓默认分支的 baseline SHA 创建。
- Unit `done`：本项目 MR 已合入声明 target。合入提交须可由 target、保留其提交的父 Unit 合入链、集成分支或已合入根 MR 的 source head 追溯。`done` 不代表交付，也不替代后继 target 的依赖检查。
- 根 MR：集成分支含全部 Unit 合入提交才可开始根收口。按 [提交规则](submit.md#mr-角色direct--unit--root) 查找或创建唯一根 MR 并回写指针。`CARRIER review` 仅表示 root head 具备全部 Unit 的祖先，不表示验证或评审通过。
- `CARRIER delivered`：根 MR 已合入消费仓默认分支、land commit 可从消费仓默认分支到达，且根 source head 包含全部 Unit merge commit。这是 Git 集成事实，不代表 E2E、UAT、产品或业务验收。

## Stable Ancestry

Unit `done` 与 `CARRIER delivered` 都按 commit ancestry 判定，不得改写已合入提交：

- 树内和根 MR 合入都保留源 head 和已合入子提交。使用可读回当次落地 SHA 的合入方式。快进必须有 GitLab 原生落地 SHA 证明，且与源 head 一致；若项目不能读回该证据，使用保留提交的 merge commit，不用当前分支可达性代替。不得 squash 或改写提交。
- 分支一旦接收了已合入的子 Unit MR，就不再 rebase 或 force-push；同步上游或消费仓默认分支一律用 `git merge`。未推送、未接收子合入的分支才可 rebase。
- 父 Unit 分支只在所有以它为 target 的 Unit MR 已 `done` 后才向上合入；否则合入后的源分支删除可能被 GitLab 自动 retarget 子 MR，使其 target 偏离 Plan。
  父分支的子 Unit 不能直接或间接 `Depends on` 该父 Unit 的 `done`。需要父 Unit 先合入才能开工的后继，使用集成分支作 target；发现循环等待则回 `to-plan` 修订，不临时 retarget 绕过。
- 父分支出现新 head 时，只同步受影响子分支并复验，兄弟分支不动。

## Authority Boundary & Design Amendment

消费仓默认分支拥有已接受的 L1–L4 SSOT 与 L4 Contract。

实施或树内推进中若发现需要改变 L2 `US/AC/EX`、L3 `Module Seams` / `Domain` 或 L4 Contract（设计图、`E2E/FT/PBT` 账本），默认停止受影响 Unit 并按单级向上移交发起消费仓默认分支上的 Design Amendment；Amendment 合入后由拓扑写者把消费仓默认分支 `git merge` 进集成分支，受影响分支按上节同步并重跑门禁。唯一例外是满足上文 [Single-Unit Direct Fast-Track](#autopilot-full-direct-to-default-branch) 全部准入条件的完整单 Unit：在获用户显式混合写面授权后，可于同一 Direct MR 内完成非弱化契约、Red-first 测试与实现的单轮双闭环交付。

## Landing（merge-ready 停步 vs 显式授权合入）

- **merge-ready 停步（默认）**：将 MR 推进至 merge-ready（pipeline 成功、必需审批通过、`detailed_merge_status` 可合入、无未决 `blocker/should` 评审项）后立即停止，交由人工确认合并。专项看护步骤见归档剧本 [babysit](../../engineering-playbooks/playbooks/babysit.md)，仅在用户点名时 opt-in。
- **显式授权合入（[ship-workflow](../SKILL.md)）**：进入消费仓默认分支的直推 MR 与根 MR，每次 merge 都须取得当前用户针对具体 MR、target branch 与 verified head SHA 的明确授权；当用户已明确授权本 Plan 向非消费仓默认分支 `Target` 栈式推进时，树内达标的 Unit MR 合入解析后的非消费仓默认分支 `Target` 按 [interaction gates](interaction-gates.md) 复用该授权。提交 merge 前回读并核对当前 target、head、审批、pipeline 和随 merge 关票或删除分支的副作用，证据变化则按 [interaction gates](interaction-gates.md) 重新核对授权。使用 `glab mr merge <iid> --sha <verified-head> --auto-merge=false`，中间 MR 禁用 squash。树内自叶向根合入，子 Unit 先入父分支，Unit 入集成分支，最后根 MR 入消费仓默认分支；兄弟 MR 互不阻塞。每次合入后实时回读 target ancestry（`git merge-base --is-ancestor`）并对照 Parent Plan DAG 刷新可执行前沿。
- GitLab 必需审批、pipeline 与 merge 检查对每个 Unit MR 与根 MR 原样生效：项目未强制 pipeline 成功时也要求当前 head pipeline 成功，不修改审批规则、不跳过 pipeline、不以本地结果代替。
