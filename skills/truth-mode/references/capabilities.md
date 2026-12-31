# 模型角色、宿主工具与外送边界

本页定义 [truth-mode](../SKILL.md) 的派发纪律、12 个细粒度模型角色、个人模型配置解析与回退链、独立高阶评审铁律、宿主无关能力原语及源码外送边界。

## 0. 派发纪律

- **点名角色即派发。** playbook 或工作卡写明角色时，用宿主原生工具派发，主控拆分、核对与综合。派发前运行 `<ssotctl> setup check` 解析角色绑定，OMP 的 `tasks[].agent` 填解析出的 `agent`，未绑定时不填。先按工作卡条件选分支再派发，例如 arena 没有异族模型时跳过交叉盲评。主线程更快、改动小或宿主默认委派偏好都不是跳过理由。只有宿主无派发工具、硬性禁止或用户禁止时才记 `skip: <reason>` 并汇报，playbook 中派发子代理的步骤不能以其它理由跳过。
- **brief 自带规则。** 把 [worker](../worker.md) 全文贴在 brief 开头，再写目标、任务、写面、授权与验收。不要求子代理先去读文件，低阶模型常常不读。
- **默认启用全新子代理。** 返修轮、追补指令、重试或下一队列项都派合并了完整上下文的新子代理。仅当旧代理独占昂贵本地状态（未移交的 worktree 改动或仍在运行的进程）时才续接。废弃旧代理先显式停止并核实已退出，再启动接替者。
- **传文件指针，主控对 diff 负全责。** 给子代理传精确路径、基线 SHA 与契约指针，不大段粘贴事实正文。主控亲自审查每个子代理的 diff 并独立撰写总结，不转发子代理自述。
- **独立评审缺位即保持阻塞。** direct MR、MR 树根 MR 与非实施交付需要独立评审。没有非作者的**跨模型族**独立高阶模型实际跑完时，不拿 `inline fallback`、作者同模型自审、同厂商同模型族互审（含同代变体及高/同/低推理档位）、单测全绿或 CI 通过充当评审结论（上述情况必须标 `NON_INDEPENDENT_REVIEW`），记 `BLOCKED: independent review`，保持 merge-ready 与合入关闭，并列出已跑与缺失席位。MR 树内部 Unit 不设该席位。纯探索类 fan-out 无子代理时可退化为带标注的单次顺序执行。

## 1. 12 个细粒度模型角色

模型绑定按当前宿主全局配置文件读取（`~/.claude/ssot-models.md`、`~/.codex/ssot-models.md`、`~/.config/opencode/ssot-models.md`、`~/.omp/agent/ssot-models.md`），通过 `<ssotctl> setup check` 获取解析后的 `runtime`、`paths.models` 与 `models`（对称跨 Harness 派发、实时先验与 `SessionStart` 开关归 [dispatch.md](dispatch.md)）。仓库指令与 skill 文件绝不写死环境特定模型名。全部 12 个角色定义如下：

| 角色 | 多模型面板 | 职责范围与准入要求 |
|---|---|---|
| `feature` | 否 | 从数据形状出发实现新增或变更业务行为，执行 `E2E/FT/PBT` Red-first 落点与验证 |
| `refactoring` | 否 | 保持外部可观察行为不变的结构整理、重命名、抽取、内联与去重 |
| `bug-fix` | 否 | 缺陷同表面复现、根因追踪与最小修复 |
| `perf-issue` | 否 | 单次性能退化或瓶颈追踪、基线对比与优化验证 |
| `hillclimb` | 否 | 单一量化指标的多轮假设实验、前后实测与逐轮收敛 |
| `how` | 否 | `how`（只读机制走读） 的只读架构探索与讲解代理 |
| `arena` | 是 | [arena](../workflows/arena.md) 同题多候选生成与异族交叉盲评池 |
| `swarm` | 否 | [swarm](../workflows/swarm.md) 分片覆盖审计、竞速与批量验证 worker；承接 [`ux-acceptance`](../../ux-acceptance/SKILL.md) 浏览器 Persona 走查时需具备多模态视觉能力 |
| `knowledge` | 否 | SSOT 文档、L1 至 L4 设计措辞、契约文本修订与治理说明 |
| `design` | 否 | 需求范围收敛、L1 至 L4 架构与契约设计、Delivery Plan 拆分 |
| `review` | 是 | 独立只读评审面板，承接 `design-review`、[code-review](../../code-review/SKILL.md)（首轮按 `sol-loop` 分级，命中条件时做有界增量复审）及按需 [interrogate](../workflows/interrogate.md) 与 [council](../workflows/council.md)，仅限绑定高阶推理模型 |
| `arbitration` | 否 | 跨模型评审出现未决 `blocker` 分歧时的证据核实与独立裁决，不替代人类决策 |

## 2. 配置校验、`review excludes` 与回退链

`<ssotctl> setup check` 返回 `runtime` 与顶层 `models = { present, valid, default_effort, session_hook, review_excludes, bindings, omp_agent_bindings, ignored_rows, issues, runtime_recheck_required }`。配置文件采用 `role: model [@effort]` 键值行格式（支持 `feature, refactoring: model` 合并书写；`inherit-parent` 与 `auto` 表示省略 `model` 参数在父会话模型上运行）：

- **面板与推理档位**：`MULTI_ROLES` 为 `review`、`arena`，仅这两个角色允许以逗号分隔多个条目组成面板（每项派发一个独立子代理）；其余角色最多绑定一个模型。未显式携带 `@<level>` 后缀的条目在 `default effort` 非 `session` 时自动继承 `default effort`；在 OMP 宿主下，`check` 还会对照可选 `## OMP agent bindings` 表自动解析非默认 `agent` 字段。
- **`review excludes` 门禁与 `session hook` 开关**：配置中可声明 `review excludes: mini, flash`（逗号分隔片段），`<ssotctl> setup` 与 `SessionStart` 钩子均按 `/`、`-`、`:` 词边界大小写不敏感匹配并机械拦截落入排除名单的 `review` 模型，杜绝低阶模型混入评审面板凑数。`session hook: on|off`（缺省为 `on`）控制 Claude Code、Codex 与 OpenCode 会话启动时是否自动注入 `truth-mode` 路由提示，零全局 `CLAUDE.md` / `AGENTS.md` 文件污染。

未知或退役角色行不使整表失效。`check` 将其计入 `ignored_rows` 并报告角色名，其他合法绑定照常使用；语法损坏、包含不安全内容或同角色重复冲突仍判 `valid=false`。

派发子代理时按以下顺序解析模型与推理档位：

1. **当前宿主全局 `ssot-models.md` 优先。** 当 `models.present=true` 且 `models.valid=true` 且目标角色在 `bindings` 中有记录时，按解析出的 `{ model, effort, agent }` 用当前宿主原生参数派发（`model` 为 `inherit-parent` 或 `auto` 时省略宿主 `model` 参数以继承当前会话模型）。
2. **坏表硬停指定切换。** 当 `models.present=true` 但 `models.valid=false` 时，如实报告 `models.issues`，暂停依赖指定模型切换的步骤，不消费损坏配置；不依赖模型切换的本地工作继续。
3. **宿主角色配置与当前会话回退。** 当 `models.present=false` 或目标角色未在 `ssot-models.md` 列出时，仍然派发子代理，只是不指定绑定（OMP 的 `task` 不填 `agent`），由宿主已配置的角色模型执行，宿主未配置时用当前会话模型，并如实披露实际模型身份，绝不声称多模型覆盖。
4. **高阶独立评审铁律。** 不同模型家族、独立上下文、不同评审轴是三个独立事实，必须按实情分别声明。同模型的独立子代理只是独立上下文而非多模型，同厂商同模型族互审（含同代变体及高/同/低推理档位）不算跨家族独立评审，同一会话切换人设（`inline fallback`）不算独立评审——上述情形一律显式标 `NON_INDEPENDENT_REVIEW`，不可满足核心/非平凡 MR 评审前置。无非作者跨家族高阶评审模型可运行时，评审门保持 `BLOCKED: independent review`，禁止合入；备选模型链（个人配置 `review` 面板或已信任对端）中每项同样须满足跨模型族，故障/限流时绝不静默换用同族或未授权模型。

## 3. 宿主无关能力原语

TDLE 不绑定任何单一宿主，也不在规则中枚举具体宿主的私有工具名；每个宿主启动时已将自身原生工具 schema 注入模型，只需按以下 5 项语义原语自行兑现：

| 能力原语 | 语义与硬约束 |
|---|---|
| **文件读写与命令执行** | 用当前宿主原生读/改/执行工具操作真实文件与门禁，不假定特定编辑命令名 |
| **独立上下文委托** | 派发评审、探索或并列候选时新建干净上下文，不复用作者会话；支持异族模型或外部 Harness 对端见 [dispatch.md](dispatch.md) |
| **隔离写面与绝对路径** | 并行可写任务必须各自独占独立隔离工作区（宿主原生隔离区或独立 `git worktree`）；跨工作区派发写盘子代理时，brief 中所有目标路径统一写该工作区的绝对路径，避免宿主相对路径锚点差异 |
| **任务清单与向人确认** | 用当前宿主原生步骤清单/提问能力推进多步任务与硬确认门，不在仓库内新增过程手稿 |
| **定时巡检与安全收尾** | 后台等待优先依赖宿主事件通知或单次节拍复查，不空转轮询；子代理完成或废弃前显式核实状态，PR/MR 推送后已同步且干净的临时 worktree 即可按 [Branch Disposition](../../ship-workflow/references/closeout.md#branch-disposition) 回收 |

## 4. 源码外送、托管平台与环境边界

个人模型绑定只是偏好表，不构成向新接收方外送源码的授权。调用跨接收方外部模型前，必须先通过个人配置一次性预授权目标端点与仓库范围（如 `<ssotctl> peer trust grant <id> --mode read-only --scope global|repo` 或宿主个人配置，绝不写入仓库 SSOT），或按 [interaction-gates](../../ship-workflow/references/interaction-gates.md) 与 [code-review](../../code-review/SKILL.md) 取得针对具体接收方与文件范围的显式授权，严禁夹带凭据或无关源码。已预授权的跨模型评审无需逐次中途卡交互门；未预授权时必须显式返回 `REVIEW_EGRESS_UNAUTHORIZED` 并 fail-closed，绝不静默降级为自审或换用未授权模型。部署或操作托管平台（如 Railway、Fly、Vercel、K8s 或远端主机）前必须先加载项目或宿主中对应的平台 skill，平台 skill 缺失时先向用户如实披露缺口并停下，不裸跑平台部署 CLI。工具可执行不代表目标运行面就绪，本机交叉编译不替代目标 OS 实机验证，mock 通过不替代真实端到端验收。

**浏览器 Persona 视觉能力守卫**：承接 [`ux-acceptance`](../../ux-acceptance/SKILL.md) 真实浏览器走查的子代理（默认沿用 `swarm` 绑定）需要具备多模态视觉能力的模型。若所选模型不支持图像视觉，必须强制降级为「只截屏落盘 + 只读 DOM/可见文本/属性核对」，**严禁反复 `read` 图片文件**，并在报告 `NOT_RUN` 项中显式标注视觉检视受限（`NOT_RUN: visual inspection`）。
