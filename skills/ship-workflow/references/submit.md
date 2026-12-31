# Submit

## Commit

```text
type(scope): 中文简要描述

<可选正文>

Refs #<issue-iid>
```

Subject 用中文动宾短语（`修复`、`新增`、`移除`、`调整`），不以句号结尾，尽量 50 字以内、不超过 72 字。

- type 从仓库实际在用的集合中取：`feat`、`fix`、`refactor`、`docs`、`test`、`chore`、`perf`、
  `ci`、`design`、`style`、`revert`。不确定时按变更意图分类，不按文件后缀。
- scope 沿用改动面在近期历史中的既有写法（如 `l4`、`api`、`harness`、`skills`）。
  多数 commit 带 scope 时保持一致；只有改动面确实没有稳定 scope 时才省略。
- 正文在 subject 不足以说明「为什么」时才写：破坏性变更、数据迁移、安全修复、revert 或
  非显然的取舍必须写进正文。每行折到 72 字，列表用 `-`。
- commit 的 Issue 引用放在最后一行：`Refs #<iid>`。MR 正文的关闭关键词按下文 MR 角色确定。
- 不写 "this commit"、"I"、"we"、"现在"、"目前"；不复述文件名；不加 AI 署名；不用 emoji。

## MR 正文结构（极简规范）

MR 标题与 commit subject 同风格：`type(scope): 中文简要描述`。正文用中文，开 MR 前同步最新 target 并按[下文 Pre-MR Check 第 9 条](#pre-mr-check)条件式复验受影响最小门禁；已推送或已吸收子 Unit 合入的分支只用 `git merge`，按 [Stable Ancestry](milestone-integration.md#stable-ancestry) 保留合入提交。

正文按极简结构以以下三块开头（让 reviewer 一分钟内看懂；遵守根 `AGENTS.md`，不在 MR 文本建立固化的 Review 记录）：

1. **`## 问题与为什么（Why）`**：1～3 句说明解决什么问题、采用什么方法及关联的 `US-NNNN/AC-XX` 或契约。
2. **`## 改动边界（Scope & Write surface）`**：列出所属 `Modules`、物理写面 `Write surface` 以及明确排除的非目标（Non-goals）。
3. **`## 三层 Proof 与变异测试（Verification & Hardening）`**：
   - **Static**：编译（含受影响目标平台交叉编译）、lint，及按[变更验证](../../implement/references/validation.md#gate-命令清单)适用的零散文注释与模块层序门禁（未接入时报 `NOT_RUN`）；
   - **Behavior（`FT-*` / `PBT-*`）**：报告原生 runner 对认领符号的实跑结果。按 [implement 的正式变异规定](../../implement/SKILL.md#正式变异测试) 在对应交付 diff 取证（按[变更验证](../../implement/references/validation.md#gate-命令清单)的变异门禁，未接入时报 `NOT_RUN`）。
   - **Live / E2E（`E2E-*`）**：报告真实表面或契约入口的实测证据。只有 Plan 明确归根且必须在汇合后执行的项，可在内部 Unit MR 记录为待根实跑，不写通过。评审自检按实施阶段所需证据核对，根 MR 不得留必需证据缺口。

### MR 角色（Direct / Unit / Root）

- **Direct MR（`Autopilot-full`）**：target 为消费仓默认分支。单个完整 Unit 在本 MR 完成全量验证及独立高阶评审（非平凡或核心改动须在首次 push / 开 MR 前完成跨族独立 [`code-review`](../../code-review/SKILL.md) 并清零 `blocker`/`should`，首轮有已确认 `blocker` 或触及安全/并发/数据迁移修复时完成有界增量复审；仅当调用方显式声明外层托管工作流已强制绑定当前 `HEAD` 的独立评审阶段时除外）。仅在完整交付、关票前置验收满足且授权覆盖随 merge 关票时写 `Closes #<issue-iid>`，否则用 `Refs #<issue-iid>`。
- **Unit MR（`Autopilot-stack`）**：写明 Parent、独占一行 `Unit: U-XX`、解析后的 target、base 与 head。把 `!IID` 写入 `Delivery DAG` 的 `Track`；若已用 `#Child` 追踪，则从该票用 `Refs` 关联，保留 `Unit:` 行供关联查找。只用 `Refs`。按 [implement](../../implement/SKILL.md) 在当前 target 跑认领检查与门禁；仅完整 US 汇合后才能验证的证明指向根 MR，不标通过、不转移认领。独立高阶评审留给根 MR，GitLab 必需审批和 pipeline 仍生效。
- **根 MR（`Autopilot-stack`）**：唯一从集成分支指向消费仓默认分支的 MR。查询远端发现未登记的匹配 MR 时，先核对其状态和项目，获得授权后将唯一匹配的 `!IID` 补写到 Plan，不重开；多个匹配由拓扑写者先厘清。仅确认没有旧 MR 后才按授权创建，再回写并读回。正文指向完整 Scope、Plan 和根 MR 实跑证据；独立评审写讨论，不写正文账本。仅完整交付且关票前置验收与授权齐备时用 `Closes`，否则用 `Refs`。

### SSOT MR（改动 L1–L4 设计文档）

改动 `docs/MISSION.md`、`docs/outcome/`、`docs/user-journey/`、`docs/user-story/`、`docs/domain/`、
`docs/architecture/`、`docs/contracts/` 的 MR 使用 `SSOT` 模板，并满足：

- **一次审得完**：上述路径增删合计宜不超过 400 行、文件不超过 10 个，超限时按概念拆分，由作者与评审人在审阅时把关。变更图与合并前核对仍适用。
- **变更图**：描述含一张 mermaid 图，只画本次涉及的概念及其关系；新增 `:::added`、删除
  `:::removed`、修改 `:::changed`。新增与删除标记合计超过 7 个时拆分。提交前作者先核对图里
  没有自己未打算引入的概念；AI 生成的修订同样适用。
- **合并前核对**：合并人用一句话在 MR 评论说明本次新增或删除了什么概念、为什么，并核对变更图与 diff 一致后再合并。
- **单 Unit 混合交付**：经授权走[单 Unit 直通快车道](milestone-integration.md#autopilot-full-direct-to-default-branch)协同交付 `docs/contracts/` 与代码的 Direct MR，合并遵守 Direct MR 三层 Proof 与本节变更图、审阅规模及合并前核对。

## Issue 与 MR 的挂载字段

创建 Issue 或 MR 前必须确定并挂载下表字段，一次创建时写全；创建后 read-back 实际挂载值，并确认
Issue 与 MR 关联同一 Milestone。缺项或串项时修正后再继续。

| 对象 | 字段 | 取值 |
|---|---|---|
| Issue | assignee | 执行 owner；认领流程见 [claim](claim.md) |
| Issue | labels | 按 [GitLab label](labels.md) 的轴语义，依改动面判定 |
| Issue | Milestone | 所属 Milestone；无适用者必须显式确认为空，不是默认省略 |
| MR | assignee | 当前执行 owner，不询问用户 |
| MR | labels | 按本 MR 改动面独立判定，不照抄 Issue label 集 |
| MR | reviewer | 按根目录 `CODEOWNERS` 取值，见「取值路径」；确无候选人时显式确认为空并说明 |
| MR | Milestone | 与对应 Issue 相同；无则同为空 |

GitLab Issue 没有 reviewer 字段，不伪造等价物。Milestone 与 reviewer 为空都是显式决定，不是遗漏：
在正文或评论说明理由，并满足 Pre-MR Check 第 3 条（无 Milestone 时 Issue 与 MR 同为空）。

## 取值路径

本节只定这四个挂载字段的取值来源与询问边界；授权仍遵循 [interaction gates](interaction-gates.md)。

- assignee 取执行 owner；Milestone 从对应 Issue 继承；labels 按轴语义与近期同类对象惯例取值。
- reviewer 不另行核实，按以下顺序取值，均排除当前 owner；不以相邻 MR 的 reviewer 作依据：
  1. 对应 Issue 有相关 Issue（GitLab 关联项，或正文中的 `Refs #N`）时，取与本次改动最直接相关的那张
     Issue 的 assignee；判定理由写进 MR 描述。
  2. 没有相关 Issue，或其 assignee 只有当前 owner 时，从根目录 `CODEOWNERS` 默认 owner 中任选一位。
  3. 改动含 L1/L2 路径（变更产品或用户故事意图）时，`CODEOWNERS` 中的 L1/L2 owner 必须另外评审。
     GitLab CE 的 MR 只保留一位 reviewer，故字段挂 L1/L2 owner，按前两步选出的人在 MR 描述中 @ 提及。
- 判定依据写进 MR/Issue 正文；确无适用候选时显式留空并说明理由。
- 候选只取自既有对象：不自行创建 label、Milestone 或项目成员（见 [claim](claim.md) 第 3 条）。
- 询问边界：只有归属本身不明确且存在多个同等合理候选（Milestone 归属、label 轴归属）
  时才提问；提问时列出 2-5 个具体候选、标注推荐项并说明依据，允许用户自填。
- 本规则只覆盖挂载字段，不放宽 [interaction gates](interaction-gates.md)。

字段从项目事实发现：

```bash
glab api "projects/:id/members/all?per_page=100" | jq -r '.[] | select(.username|test("bot")|not) | .username'
glab api user | jq -r .username
glab api "projects/:id/milestones?per_page=100&state=active" | jq -r '.[] | "\(.iid)\t\(.title)"'
glab label list --per-page 100
```

## 验证证据

MR 描述的验证块区分实跑结果与未跑原因：

- 已运行项写 `<command>: <result>`；失败与未跑项不得省略。
- 失败项必须附错误关键行、失败定位和修复方向；只报「失败」不可接受。
- 不适用项标 `N/A` 并写原因；适用但尚未实跑标 `NOT_RUN`，标明原因、owner 与真实执行计划，不算通过。仅完整 US 汇合后才能运行的检查可在 Unit MR 记为根 MR 验证；根就绪前仍须实跑。
- gate 结果以当次运行为准，不引用旧 pipeline 冒充当前证据。

## Pre-MR Check

创建 MR 前验证：

1. 一个 Issue MR 仍然只交付一个可独立验证的结果。
2. source branch 指向当前待审 commit；target 符合 MR role。
3. Issue 与 MR 均关联同一 Milestone；无 Milestone 时均为空。
4. Design/SSOT/L4 Coding Design Contract MR 指向消费仓默认分支。
5. 树内 Unit MR 的 target 与解析后的 Unit target 一致且不是消费仓默认分支；根 MR 的 source 为集成分支、target 为消费仓默认分支，source head 含全部 Unit merge commit。
6. Unit 门禁基线取实际 MR target 的 merge-base；根 MR 与完整 direct MR 验证相对消费仓默认分支的完整交付 diff。target 或 head 漂移导致当前证据失效时复验，不能以旧 SHA 的报告代替。
7. MR 的 assignee、labels、reviewer、Milestone 已按「Issue 与 MR 的挂载字段」确定：assignee 是当前
   执行 owner，labels 按本 MR 改动面判定而未照抄 Issue，reviewer 按「取值路径」选取（未挂字段的人已在
   描述中 @ 提及），或在确无候选人时已显式说明留空。
8. 按本次 surface 的 owner skill 取得结构、语义与适用运行验收结论：L4 设计归 `to-contract`，
   DAG 发布归 `to-plan`，实现验证归 `implement`。非平凡或核心改动的 Direct MR 须在首次 push / 开 MR 前完成独立 [`code-review`](../../code-review/SKILL.md) 并清零 `blocker`/`should`（命中触发条件时含 1 次有界增量复审；`NON_INDEPENDENT_REVIEW` 或核心安全 `unproven` 不得放行），除非调用方显式声明外层托管工作流已强制绑定当前 `HEAD` 的独立评审阶段。本节不另设集中式设计门禁或文本证明协议。
9. **最小门禁复用与条件式同步复验（禁止 push 前本地重放全量 CI）**：
   - 直接复用 [`implement`](../../implement/SKILL.md) 按[变更验证](../../implement/references/validation.md)最小 gate 原则已取得的当次通过证据，不在 push 前本地解析 `.gitlab-ci.yml` 重放全量阻塞作业；
   - 同步最新 target 分支后，**仅当上游新增提交触及本分支 `Write surface`、依赖锁文件、门禁/构建脚本或受影响测试输入时**，增量复跑受影响的最小 gate；与上述路径无交集的无关上游提交不重复重跑本地门禁；
   - 已选最小 gate 失败须在推送前修复；完整跨语言/跨服务阻塞矩阵与仅 runner 可执行作业（镜像构建、部署、Windows host、专有凭据）交由 GitLab 原生 pipeline 执行并读回结果（本地受限项在验证块如实标 `NOT_RUN` 与原因，不宣称通过）。

创建后 read-back source、target、SHA、description、Issue link、Milestone、assignee、labels、reviewer、当前 pipeline 状态、GitLab 必需审批和 merge status，核对 Unit `Track` 或根 `Root MR` 指向该 MR。创建后快照不等于 merge-ready。每个 MR 到 merge-ready 都须当前 head pipeline 成功、GitLab 必需审批通过且可合入；创建 MR 不授予 merge 权限。远端分支 HEAD 确认已同步且无未推送改动、工作区干净无占用时，可按 [Branch Disposition](closeout.md#branch-disposition) 即刻清理当前任务的临时 worktree。

---

Commit 与 MR 文案规则改编自 `JuliusBrussee/caveman` 的 `caveman-commit`，MIT License，
copyright 2026 Julius Brussee。
